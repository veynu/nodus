package service

import (
	"github.com/veynu/nodus/internal/registry"
	impl "github.com/veynu/nodus/internal/service"
	"github.com/veynu/nodus/lifecycle"
)

type Services = impl.Services
type Contract = impl.Contract
type Descriptor = impl.Descriptor
type Identity = impl.Identity
type ChangeEvent = impl.ChangeEvent
type ChangeKind = impl.ChangeKind

const (
	Registered   = impl.Registered
	Replaced     = impl.Replaced
	Unregistered = impl.Unregistered
)

type Options = impl.Options
type Unavailable = impl.Unavailable

var ErrUnavailable = impl.ErrUnavailable

type Registry = registry.Registry

func New(l *lifecycle.Lifecycle, registries ...*Registry) *Services {
	return impl.New(l, registries...)
}
