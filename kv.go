package nodus

import "sync"

type Key[T any] struct {
	namespace string
	name      string
}

func NewKey[T any](namespace, name string) Key[T] {
	return Key[T]{namespace: namespace, name: name}
}

func (k Key[T]) Namespace() string { return k.namespace }
func (k Key[T]) Name() string      { return k.name }

type KV struct {
	values   sync.Map
	channels sync.Map
	parent   *KV
}

func (s *KV) Channel[T any](name string, capacity ...int) chan T {
	for s.parent != nil {
		s = s.parent
	}

	k := Key[chan T]{name: name}

	value, loaded := s.channels.Load(k)
	if !loaded {
		size := 0
		if len(capacity) > 0 {
			size = capacity[0]
		}

		if size < 0 {
			panic("nodus: negative channel capacity")
		}

		value, _ = s.channels.LoadOrStore(k, sync.OnceValue(func() chan T { return make(chan T, size) }))
	}

	open, ok := value.(func() chan T)
	if !ok {
		panic("nodus: invalid channel type")
	}

	return open()
}

func (s *KV) Set[T any](k Key[T], v T) { s.values.Store(k, v) }

func (s *KV) Lookup[T any](k Key[T]) (T, bool) {
	for current := s; current != nil; current = current.parent {
		if v, ok := current.values.Load(k); ok {
			value, _ := v.(T)

			return value, true
		}
	}

	var zero T

	return zero, false
}

func (s *KV) LookupOr[T any](k Key[T], fallback T) T {
	if v, ok := s.Lookup(k); ok {
		return v
	}

	return fallback
}

func (s *KV) With[T any](k Key[T], v T) *KV {
	overlay := &KV{parent: s}
	overlay.values.Store(k, v)

	return overlay
}

type KeyChangeEvent[T any] struct {
	Source   *KV
	Key      Key[T]
	Previous T
	Present  bool
	Value    T
}

func (s *KV) Swap[T any](k Key[T], v T) (T, bool) {
	old, ok := s.values.Swap(k, v)
	if !ok && s.parent != nil {
		return s.parent.Lookup(k)
	}

	value, _ := old.(T)

	return value, ok
}
