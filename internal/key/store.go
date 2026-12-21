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

func (s *Store) LookupOr[T any](k Key[T], fallback T) T {
	if v, ok := s.Lookup(k); ok {
		return v
	}

	return fallback
}

func (s *Store) With[T any](k Key[T], v T) *Store {
	overlay := &Store{parent: s}
	overlay.values.Store(k, v)

	return overlay
}

type ChangeEvent[T any] struct {
	Source   *Store
	Key      Key[T]
	Previous T
	Present  bool
	Value    T
}

func Swap[T any](s *Store, k Key[T], v T) (T, bool) {
	old, ok := s.values.Swap(k, v)
	if !ok && s.parent != nil {
		return s.parent.Lookup(k)
	}

	value, _ := old.(T)

	return value, ok
}
