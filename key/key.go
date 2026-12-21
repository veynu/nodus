package key

import impl "github.com/veynu/nodus/internal/key"

type (
	Key[T any] = impl.Key[T]
	Store      = impl.Store
)

func New[T any](namespace, name string) Key[T] { return impl.New[T](namespace, name) }

type ChangeEvent[T any] = impl.ChangeEvent[T]
