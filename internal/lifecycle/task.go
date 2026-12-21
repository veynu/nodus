package lifecycle

import (
	"context"
	"errors"
	"math"
)

func (l *Lifecycle) Begin() bool {
	for {
		n := l.busy.Load()
		if n < 0 || !l.Active() {
			return false
		}

		if l.busy.CompareAndSwap(n, n+1) {
			return true
		}
	}
}

func (l *Lifecycle) End() {
	if l.busy.Add(-1) == math.MinInt64 {
		close(l.drained)
	}
}

func (l *Lifecycle) Go(fn func(context.Context) error) error {
	if !l.Begin() {
		return ErrClosed
	}
	go func() {
		defer l.End()

		if err := fn(l); err != nil && !errors.Is(err, l.Err()) {
			for {
				old := l.taskErr.Load()

				next := err
				if old != nil {
					next = errors.Join(*old, err)
				}

				if l.taskErr.CompareAndSwap(old, &next) {
					break
				}
			}

			l.Stop(err)
		}
	}()

	return nil
}

func (l *Lifecycle) Do(fn func() error) error {
	if !l.Begin() {
		return ErrClosed
	}
	defer l.End()

	return fn()
}
