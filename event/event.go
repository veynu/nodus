package event

import (
	impl "github.com/veynu/nodus/internal/event"
	"github.com/veynu/nodus/internal/scope"
	"github.com/veynu/nodus/lifecycle"
)

type Events = impl.Events
type Options = impl.Options
type Stoppable = impl.Stoppable

func New(l *lifecycle.Lifecycle, registries ...*scope.Registry) *Events {
	return impl.New(l, registries...)
}
