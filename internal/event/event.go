package event

import (
	"github.com/veynu/nodus/internal/lifecycle"
	"github.com/veynu/nodus/internal/scope"
)

type Stoppable interface {
	Stopped() bool
}

type Events struct {
	l *lifecycle.Lifecycle
	r *scope.Registry
}

func New(l *lifecycle.Lifecycle, registries ...*scope.Registry) *Events {
	var r *scope.Registry
	if len(registries) > 0 {
		r = registries[0]
	}
	if r == nil {
		r = new(scope.Registry)
	}
	return &Events{l: l, r: r}
}
