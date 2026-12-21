package plugin

import (
	"github.com/veynu/nodus"
	impl "github.com/veynu/nodus/internal/plugin"
)

type (
	Plugin      = impl.Plugin
	Manager     = impl.Manager
	Disabler    = impl.Disabler
	Func        = impl.Func
	Factory     = impl.Factory
	State       = impl.State
	ChangeKind  = impl.ChangeKind
	Snapshot    = impl.Snapshot
	ChangeEvent = impl.ChangeEvent
)

const (
	Registered   = impl.Registered
	Unregistered = impl.Unregistered
	Activated    = impl.Activated
	Deactivated  = impl.Deactivated
	Failed       = impl.Failed

	Disabled      = impl.Disabled
	Enabling      = impl.Enabling
	Enabled       = impl.Enabled
	Disabling     = impl.Disabling
	Restarting    = impl.Restarting
	Unregistering = impl.Unregistering
)

func New(parent *nodus.Context) *Manager { return impl.New(parent) }
