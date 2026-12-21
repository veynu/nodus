package nodus

type Plugin interface {
	Enable(ctx *Context) error
}

type Disabler interface {
	Disable(ctx *Context) error
}

type Func func(*Context) error

func (f Func) Enable(c *Context) error { return f(c) }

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

type PluginChangeKind uint8

const (
	PluginRegistered PluginChangeKind = iota + 1
	PluginUnregistered
	Activated
	Deactivated
	Failed
)

type Snapshot struct {
	State   State
	Plugin  Plugin
	Context *Context
}

type PluginChangeEvent struct {
	Manager           *Manager
	Name              string
	Kind              PluginChangeKind
	Previous, Current *Snapshot
	Cause             error
	Err               error
}
