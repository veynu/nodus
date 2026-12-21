package lifecycle

import (
	"errors"
	"io"
	"sync/atomic"

	"github.com/veynu/nodus/internal/utils"
)

type registration struct {
	owner    *Lifecycle
	resource io.Closer
	next     *registration
	started  atomic.Bool
	done     chan struct{}
	err      error
}

func (r *registration) Close() error {
	if !r.started.CompareAndSwap(false, true) {
		select {
		case <-r.done:
			return r.err
		default:
		}
		if utils.InCallback() {
			return ErrReentrant
		}
		<-r.done
		return r.err
	}
	l := r.owner
	l.cleaning.Add(1)
	defer l.cleaning.Add(-1)
	r.err = r.resource.Close()
	r.resource = nil
	if l.resources.Load() != nil {
		g := l.graph.lock()
		if head := l.resources.Load(); head != nil {
			if head != r || !l.resources.CompareAndSwap(r, r.next) {
				for prev := l.resources.Load(); prev != nil; prev = prev.next {
					if prev.next == r {
						prev.next = r.next
						break
					}
				}
			}
			r.next = nil
		}
		g.Unlock()
	}
	close(r.done)
	return r.err
}

func (l *Lifecycle) Register(resource io.Closer) (io.Closer, error) {
	if resource == nil {
		return nil, errors.New("nil resource")
	}
	if !l.Begin() {
		return nil, ErrClosed
	}
	r := &registration{owner: l, resource: resource, done: make(chan struct{})}
	for {
		r.next = l.resources.Load()
		if l.resources.CompareAndSwap(r.next, r) {
			break
		}
	}
	l.End()
	return r, nil
}

func (l *Lifecycle) Initialize(init func() (io.Closer, error)) (io.Closer, error) {
	var handle io.Closer
	err := l.Do(func() error {
		resource, err := init()
		if err == nil {
			handle, err = l.Register(resource)
		}
		if err != nil && resource != nil {
			return errors.Join(err, resource.Close())
		}
		return err
	})
	return handle, err
}
