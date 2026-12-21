package service

import (
	"iter"
	"reflect"

	"github.com/veynu/nodus/internal/registry"
)

func (s *Services) Get[T any](names ...string) (T, bool) {
	if s.owner.Active() {
		for _, e := range registry.Providers(s.registry, reflect.TypeFor[T]()) {
			if p, ok := s.selection.Resolve(e, names); ok {
				v, _ := p.value.(T)

				return v, true
			}
		}
	}

	var zero T

	return zero, false
}

func (s *Services) All[T any](names ...string) iter.Seq[T] {
	return func(yield func(T) bool) {
		for _, e := range registry.Providers(s.registry, reflect.TypeFor[T]()) {
			if !s.owner.Active() {
				return
			}

			if p, ok := s.selection.Resolve(e, names); ok {
				v, _ := p.value.(T)
				if !yield(v) {
					return
				}
			}
		}
	}
}
