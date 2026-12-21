package lifecycle

import (
	"errors"
	"io"
	"sync/atomic"
)

type CloseFunc func() error

func (f CloseFunc) Close() error { return f() }

type Registration struct {
	after      func(error)
	Owner      *Lifecycle
	resource   io.Closer
	prev, next *Registration
	started    atomic.Bool
	done       chan struct{}
	err        error
}

func (r *Registration) Active() bool { return !r.started.Load() && r.Owner.Active() }

func (r *Registration) Close() error {
	if !r.Revoke() {
		<-r.done
	}

	return r.err
}

func (r *Registration) Revoke() bool {
	if !r.started.CompareAndSwap(false, true) {
		return false
	}

	l := r.Owner
	r.err = r.resource.Close()
	r.resource = nil

	l.mu.Lock()
	if r.prev != nil {
		r.prev.next = r.next
	} else if l.resources == r {
		l.resources = r.next
	}

	if r.next != nil {
		r.next.prev = r.prev
	}

	r.prev, r.next = nil, nil
	l.mu.Unlock()

	close(r.done)

	if r.after != nil {
		r.after(r.err)
		r.after = nil
	}

	return true
}

func (l *Lifecycle) Register(resource io.Closer) (io.Closer, error) {
	if resource == nil {
		return nil, errors.New("nil resource")
	}

	if !l.Begin() {
		return nil, ErrClosed
	}

	r := RegisterPending(l, resource, nil)
	l.End()

	return r, nil
}

func RegisterPending(l *Lifecycle, resource io.Closer, after func(error)) *Registration {
	r := &Registration{after: after, Owner: l, resource: resource, done: make(chan struct{})}
	l.mu.Lock()

	r.next = l.resources
	if r.next != nil {
		r.next.prev = r
	}

	l.resources = r
	l.mu.Unlock()

	return r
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
