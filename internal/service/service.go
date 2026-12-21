package service

import (
	"github.com/veynu/nodus/internal/lifecycle"
	"github.com/veynu/nodus/internal/scope"
)

type Services struct {
	owner     *lifecycle.Lifecycle
	registry  *scope.Registry
	selection *selection
	previous  *scope.Entry
}

func New(l *lifecycle.Lifecycle, registries ...*scope.Registry) *Services {
	var r *scope.Registry
	if len(registries) > 0 {
		r = registries[0]
	}
	if r == nil {
		r = new(scope.Registry)
	}
	return &Services{owner: l, registry: r}
}
