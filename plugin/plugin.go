package plugin

import (
	"github.com/veynu/nodus"
	impl "github.com/veynu/nodus/internal/plugin"
)

type Plugin = impl.Plugin
type Manager = impl.Manager

func New(parent *nodus.Context) *Manager { return impl.New(parent) }
