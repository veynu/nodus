package key

type Key[T any] struct {
	namespace string
	name      string
}

func New[T any](namespace, name string) Key[T] {
	return Key[T]{namespace: namespace, name: name}
}
