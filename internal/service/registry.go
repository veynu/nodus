package service

import (
	"iter"
	"reflect"
)

func (s *Services) Get[T any](names ...string) (T, bool) {
	if s.owner.Active() {
		for _, e := range s.registry.Providers(reflect.TypeFor[T]()) {
			if value, ok := s.selection.Resolve(e, names); ok {
				v, _ := value.(T)
				return v, true
			}
		}
	}
	var zero T
	return zero, false
}

func (s *Services) All[T any](names ...string) iter.Seq[T] {
	return func(yield func(T) bool) {
		for _, e := range s.registry.Providers(reflect.TypeFor[T]()) {
			if !s.owner.Active() {
				return
			}
			if value, ok := s.selection.Resolve(e, names); ok {
				v, _ := value.(T)
				if !yield(v) {
					return
				}
			}
		}
	}
}
