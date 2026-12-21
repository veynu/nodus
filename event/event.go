package event

import (
	impl "nodus/internal/event"
	"nodus/internal/scope"
	"nodus/lifecycle"
)

type Events = impl.Events
type Options = impl.Options
type Stoppable = impl.Stoppable

func New(l *lifecycle.Lifecycle, registries ...*scope.Registry) *Events {
	return impl.New(l, registries...)
}
