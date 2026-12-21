package event

import (
	"errors"
	"io"
	"reflect"
	"sync"

	"github.com/veynu/nodus/internal/lifecycle"
	"github.com/veynu/nodus/internal/registry"
)

type Options struct {
	Priority uint8
	Once     bool
}

func (e *Events) Listen[T any](fn func(T) error, options ...Options) (io.Closer, error) {
	if e == nil || e.l == nil || e.r == nil {
		return nil, errors.New("event: nil domain")
	}

	if fn == nil {
		return nil, errors.New("event: nil listener")
	}

	var opt Options
	if len(options) > 0 {
		opt = options[0]
	}

	if !e.l.Begin() {
		return nil, lifecycle.ErrClosed
	}

	defer e.l.End()

	cb := &listener[T]{fn: fn, once: opt.Once}
	entry := &cb.entry
	entry.Type, entry.Priority, entry.Value = reflect.TypeFor[T](), opt.Priority, cb

	entry.Registration = lifecycle.RegisterPending(e.l, lifecycle.CloseFunc(func() error {
		entry.Remove()

		return nil
	}), nil)
	if err := registry.Add(e.r, entry, nil); err != nil {
		_ = entry.Close()

		return nil, err
	}

	return entry.Registration, nil
}

type listener[T any] struct {
	entry   registry.Entry
	fn      func(T) error
	once    bool
	mu      sync.Mutex
	running bool
	pending []T
}
