package service

import (
	"github.com/veynu/nodus/internal/scope"
	impl "github.com/veynu/nodus/internal/service"
	"github.com/veynu/nodus/lifecycle"
)

type Services = impl.Services
type Contract = impl.Contract
type Descriptor = impl.Descriptor
type Options = impl.Options
type Unavailable = impl.Unavailable

var ErrUnavailable = impl.ErrUnavailable

func New(l *lifecycle.Lifecycle, registries ...*scope.Registry) *Services {
	return impl.New(l, registries...)
}
