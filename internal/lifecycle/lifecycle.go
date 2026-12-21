package lifecycle

import (
	"context"
	"errors"
	"maps"
	"math"
	"slices"
	"sync/atomic"
)

var (
	ErrReentrant  = errors.New("shutdown pending: callback cannot wait for active callbacks")
	ErrClosed     = errors.New("lifecycle closed")
	ErrCycle      = errors.New("cyclic lifecycle dependency")
	ErrDependency = errors.New("dependency withdrawn")
)

type baseContext = context.Context

type Lifecycle struct {
	baseContext
	cancel    context.CancelCauseFunc
	stop      func() bool
	graph     *graph
	parent    *Lifecycle
	children  map[*Lifecycle]bool
	uses      atomic.Pointer[map[*Dependency]struct{}]
	resources atomic.Pointer[Registration]
	busy      atomic.Int64
	hooks     atomic.Pointer[hook]
	observer  func(error) func(error)
	drained   chan struct{}
	closing   atomic.Bool
	done      chan struct{}
	taskErr   atomic.Pointer[error]
	err       error
}

func New(parent context.Context) *Lifecycle {
	if parent == nil {
		parent = context.Background()
	}

	ctx, cancel := context.WithCancelCause(parent)

	l := &Lifecycle{
		baseContext: ctx,
		cancel:      cancel,
		graph:       new(graph),
		done:        make(chan struct{}),
		drained:     make(chan struct{}),
		children:    make(map[*Lifecycle]bool),
	}
	if parent.Done() != nil {
		l.graph.Lock()
		l.stop = context.AfterFunc(parent, func() { l.Stop(context.Cause(parent)) })
		l.graph.Unlock()
	}

	return l
}

func (l *Lifecycle) Child() *Lifecycle {
	ctx, cancel := context.WithCancelCause(l.baseContext)
	c := &Lifecycle{
		baseContext: ctx,
		cancel:      cancel,
		graph:       l.graph,
		parent:      l, done: make(chan struct{}),
		drained:  make(chan struct{}),
		children: make(map[*Lifecycle]bool),
	}
	g := l.graph.lock()

	ok := l.Active()
	if ok {
		l.children[c] = true
	}
	g.Unlock()

	if !ok {
		c.Stop(ErrClosed)
	}

	return c
}

func (l *Lifecycle) Active() bool { return !l.closing.Load() && l.Err() == nil }

func (l *Lifecycle) Closed() <-chan struct{} { return l.done }

func (l *Lifecycle) Stop(cause error) {
	if l.closing.Load() {
		return
	}

	g := l.graph.lock()
	if l.closing.Swap(true) {
		g.Unlock()

		return
	}

	children := slices.AppendSeq(make([]*Lifecycle, 0, len(l.children)), maps.Keys(l.children))
	notify := l.observer
	l.observer = nil
	g.Unlock()

	if l.stop != nil {
		l.stop()
	}

	l.cancel(cause)

	go func() {
		var closed func(error)
		if notify != nil {
			closed = notify(context.Cause(l))
		}

		for _, c := range children {
			if c.parent == l {
				c.Stop(cause)
			} else {
				c.Stop(ErrDependency)
			}
		}

		var failures []error

		for _, c := range children {
			<-c.done

			if c.err != nil {
				failures = append(failures, c.err)
			}
		}

		if l.busy.Add(math.MinInt64) != math.MinInt64 {
			<-l.drained
		}

		for h := l.hooks.Swap(nil); h != nil; h = h.next {
			if err := h.fn(); err != nil {
				failures = append(failures, err)
			}
		}

		g := l.graph.lock()
		head := l.resources.Swap(nil)
		g.Unlock()

		for head != nil {
			resource := head
			head = resource.next

			resource.next = nil
			if err := resource.Close(); err != nil {
				failures = append(failures, err)
			}
		}

		if err := l.taskErr.Swap(nil); err != nil {
			failures = append(failures, *err)
		}

		l.err = errors.Join(failures...)

		g = l.graph.lock()
		if l.parent != nil {
			delete(l.parent.children, l)
		}

		if deps := l.uses.Swap(nil); deps != nil {
			for d := range *deps {
				delete(d.users, l)
				delete(d.owner.children, l)
			}
		}

		close(l.done)
		g.Unlock()

		if closed != nil {
			closed(l.err)
		}
	}()
}

func (l *Lifecycle) Close() error { return l.CloseContext(context.Background()) }

func (l *Lifecycle) CloseContext(ctx context.Context) error {
	l.Stop(context.Canceled)

	select {
	case <-l.done:
		return l.err
	default:
	}

	select {
	case <-l.done:
		return l.err
	case <-ctx.Done():
		return ctx.Err()
	}
}

type hook struct {
	fn   func() error
	next *hook
}

func (l *Lifecycle) BeforeCleanup(fn func() error) error {
	if fn == nil {
		return errors.New("nil cleanup hook")
	}

	if !l.Begin() {
		return ErrClosed
	}
	defer l.End()

	h := &hook{fn: fn}
	for {
		h.next = l.hooks.Load()
		if l.hooks.CompareAndSwap(h.next, h) {
			return nil
		}
	}
}

type ClosingEvent struct {
	Source *Lifecycle
	Cause  error
}

type ClosedEvent struct {
	Source *Lifecycle
	Cause  error
	Err    error
}

func Observe(l *Lifecycle, fn func(error) func(error)) {
	g := l.graph.lock()
	if !l.closing.Load() {
		l.observer = fn
	}
	g.Unlock()
}
