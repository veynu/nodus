package lifecycle

import (
	"context"

	impl "github.com/veynu/nodus/internal/lifecycle"
)

type Lifecycle = impl.Lifecycle
type CloseFunc = impl.CloseFunc
type Dependency = impl.Dependency

var (
	ErrReentrant  = impl.ErrReentrant
	ErrClosed     = impl.ErrClosed
	ErrCycle      = impl.ErrCycle
	ErrDependency = impl.ErrDependency
)

func New(parent context.Context) *Lifecycle { return impl.New(parent) }
func InCallback() bool                      { return impl.InCallback() }

type ClosingEvent = impl.ClosingEvent
type ClosedEvent = impl.ClosedEvent
