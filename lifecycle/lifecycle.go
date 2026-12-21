package lifecycle

import (
	"context"

	impl "github.com/veynu/nodus/internal/lifecycle"
)

type (
	Lifecycle  = impl.Lifecycle
	CloseFunc  = impl.CloseFunc
	Dependency = impl.Dependency
)

var (
	ErrReentrant  = impl.ErrReentrant
	ErrClosed     = impl.ErrClosed
	ErrCycle      = impl.ErrCycle
	ErrDependency = impl.ErrDependency
)

func New(parent context.Context) *Lifecycle { return impl.New(parent) }
func InCallback() bool                      { return impl.InCallback() }

type (
	ClosingEvent = impl.ClosingEvent
	ClosedEvent  = impl.ClosedEvent
)
