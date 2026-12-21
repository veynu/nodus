package plugin

import (
	"github.com/veynu/nodus"
	impl "github.com/veynu/nodus/internal/plugin"
)

type Plugin = impl.Plugin
type Manager = impl.Manager
type Disabler = impl.Disabler
type Func = impl.Func
type Factory = impl.Factory
type State = impl.State
type ChangeKind = impl.ChangeKind
type Snapshot = impl.Snapshot
type ChangeEvent = impl.ChangeEvent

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
