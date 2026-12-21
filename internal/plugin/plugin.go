package plugin

import "github.com/veynu/nodus/internal/core"

type Plugin interface {
	Enable(ctx *core.Context) error
}

type Disabler interface {
	Disable(ctx *core.Context) error
}

type Func func(*core.Context) error

func (f Func) Enable(c *core.Context) error { return f(c) }

type Factory func() Plugin

type State uint8

const (
	Disabled State = iota
	Enabling
	Enabled
	Disabling
	Restarting
	Unregistering
)

type ChangeKind uint8

const (
	Registered ChangeKind = iota + 1
	Unregistered
	Activated
	Deactivated
	Failed
)

type Snapshot struct {
	State   State
	Plugin  Plugin
	Context *core.Context
}

type ChangeEvent struct {
	Manager           *Manager
	Name              string
	Kind              ChangeKind
	Previous, Current *Snapshot
	Cause             error
	Err               error
}
