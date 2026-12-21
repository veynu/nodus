package service

import (
	"nodus/internal/scope"
	impl "nodus/internal/service"
	"nodus/lifecycle"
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
