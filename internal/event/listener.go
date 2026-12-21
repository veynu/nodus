package event

import (
	"errors"
	"io"
	"reflect"

	"github.com/veynu/nodus/internal/scope"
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
	entry := &scope.Entry{
		Type:     reflect.TypeFor[T](),
		Priority: opt.Priority,
		Owner:    e.l,
	}
	entry.Value = listener[T]{fn: fn, once: opt.Once}
	return e.r.Add(entry, nil, nil)
}

type listener[T any] struct {
	fn   func(T) error
	once bool
}
