package lifecycle

import (
	"context"
	"errors"
	"math"
	"sync/atomic"

	"github.com/veynu/nodus/internal/utils"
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
	resources atomic.Pointer[registration]
	busy      atomic.Int64
	cleaning  atomic.Int64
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

	children := make([]*Lifecycle, 0, len(l.children))
	for c := range l.children {
		children = append(children, c)
	}
	g.Unlock()
	if l.stop != nil {
		l.stop()
	}
	l.cancel(cause)
	go func() {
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
		g := l.graph.lock()
		head := l.resources.Swap(nil)
		g.Unlock()
		for head != nil {
			next := head.next
			head.next = nil
			if err := head.Close(); err != nil {
				failures = append(failures, err)
			}
			head = next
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
	if utils.InCallback() {
		g := l.graph.lock()
		seen := make(map[*Lifecycle]bool)
		stack := []*Lifecycle{l}
		for len(stack) > 0 {
			n := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if seen[n] {
				continue
			}
			seen[n] = true
			if n.busy.Load()&math.MaxInt64 != 0 || n.cleaning.Load() != 0 {
				g.Unlock()
				return ErrReentrant
			}
			for c := range n.children {
				stack = append(stack, c)
			}
		}
		g.Unlock()
	}
	select {
	case <-l.done:
		return l.err
	case <-ctx.Done():
		return ctx.Err()
	}
}
