package key

import "sync"

type Store struct {
	values sync.Map
	parent *Store
}

func (s *Store) Set[T any](k Key[T], v T) { s.values.Store(k, v) }

func (s *Store) Lookup[T any](k Key[T]) (T, bool) {
	for current := s; current != nil; current = current.parent {
		if v, ok := current.values.Load(k); ok {
			value, _ := v.(T)
			return value, true
		}
	}
	var zero T
	return zero, false
}

func (s *Store) With[T any](k Key[T], v T) *Store {
	overlay := &Store{parent: s}
	overlay.values.Store(k, v)
	return overlay
}
