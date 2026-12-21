package service

import (
	"crypto/rand"
	"errors"
	"io"
	"reflect"
	"slices"
	"unicode/utf8"

	"github.com/veynu/nodus/internal/scope"
)

type Options struct {
	Names    []string
	Priority uint8
}

func (s *Services) Provide[T any](value T, options ...Options) (io.Closer, error) {
	var o Options
	if len(options) > 0 {
		o = options[0]
	}
	t := reflect.TypeFor[T]()
	e := &scope.Entry{Type: t, Value: value, Owner: s.owner, Priority: 255 - o.Priority, Dependency: s.owner.Dependency()}
	if q := s.selection; q != nil {
		if !q.contract.Valid() || q.instance != "" {
			return nil, errors.New("publishing requires a valid contract without an instance filter")
		}
		for _, n := range o.Names {
			if !utf8.ValidString(n) {
				return nil, errors.New("invalid provider alias")
			}
		}
		e.Names = slices.Clone(o.Names)
		e.Value = &binding{selection: selection{contract: q.contract, instance: rand.Text()}, value: value}
	} else {
		e.Names = make([]string, len(o.Names), len(o.Names)+2)
		copy(e.Names, o.Names)
		for _, typ := range []reflect.Type{t, reflect.TypeOf(value)} {
			if typ == nil {
				continue
			}
			for typ.Kind() == reflect.Pointer && typ.Name() == "" {
				typ = typ.Elem()
			}
			if n := typ.Name(); n != "" && !slices.Contains(e.Names, n) {
				e.Names = append(e.Names, n)
			}
		}
	}
	return s.registry.Add(e, s.previous, nil)
}

func (s *Services) Replace[T any](old io.Closer, value T, options ...Options) (io.Closer, error) {
	previous, ok := old.(*scope.Entry)
	if !ok || previous.Dependency == nil || previous.Owner != s.owner || previous.Type != reflect.TypeFor[T]() {
		return nil, errors.New("invalid service registration")
	}
	if _, ok := s.selection.Resolve(previous, nil); !ok {
		return nil, errors.New("service registration does not match selection")
	}
	if b, ok := previous.Value.(*binding); ok && b.remote {
		return nil, errors.New("remote providers are owned by the importing connection")
	}
	target := *s
	target.previous = previous
	return target.Provide[T](value, options...)
}
