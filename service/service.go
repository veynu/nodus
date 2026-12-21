package service

import (
	"github.com/veynu/nodus/internal/registry"
	impl "github.com/veynu/nodus/internal/service"
	"github.com/veynu/nodus/lifecycle"
)

type (
	Services    = impl.Services
	Contract    = impl.Contract
	Descriptor  = impl.Descriptor
	Identity    = impl.Identity
	ChangeEvent = impl.ChangeEvent
	ChangeKind  = impl.ChangeKind
)

const (
	Registered   = impl.Registered
	Replaced     = impl.Replaced
	Unregistered = impl.Unregistered
)

type (
	Options     = impl.Options
	Unavailable = impl.Unavailable
)

var ErrUnavailable = impl.ErrUnavailable

type Registry = registry.Registry

func New(l *lifecycle.Lifecycle, registries ...*Registry) *Services {
	return impl.New(l, registries...)
}
