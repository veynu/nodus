package key

import impl "nodus/internal/key"

type Key[T any] = impl.Key[T]
type Store = impl.Store

func New[T any](namespace, name string) Key[T] { return impl.New[T](namespace, name) }
