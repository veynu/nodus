package service

import (
	"github.com/veynu/nodus/internal/lifecycle"
	"github.com/veynu/nodus/internal/registry"
)

type Services struct {
	owner     *lifecycle.Lifecycle
	registry  *registry.Registry
	selection *selection
	previous  *registry.Entry
	importing bool
}

func New(l *lifecycle.Lifecycle, registries ...*registry.Registry) *Services {
	view := &Services{owner: l}
	if len(registries) > 0 {
		view.registry = registries[0]
	}

	if view.registry == nil {
		view.registry = new(registry.Registry)
	}

	return view
}
