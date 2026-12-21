package event

import (
	"github.com/veynu/nodus/internal/lifecycle"
	"github.com/veynu/nodus/internal/registry"
)

type Stoppable interface {
	Stopped() bool
}

type Events struct {
	l *lifecycle.Lifecycle
	r *registry.Registry
}

func New(l *lifecycle.Lifecycle, registries ...*registry.Registry) *Events {
	view := &Events{l: l}
	if len(registries) > 0 {
		view.r = registries[0]
	}

	if view.r == nil {
		view.r = new(registry.Registry)
	}

	return view
}
