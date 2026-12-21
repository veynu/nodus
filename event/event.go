package event

import (
	impl "github.com/veynu/nodus/internal/event"
	"github.com/veynu/nodus/internal/registry"
	"github.com/veynu/nodus/lifecycle"
)

type (
	Events    = impl.Events
	Options   = impl.Options
	Stoppable = impl.Stoppable
)

type Registry = registry.Registry

func New(l *lifecycle.Lifecycle, registries ...*Registry) *Events {
	return impl.New(l, registries...)
}
