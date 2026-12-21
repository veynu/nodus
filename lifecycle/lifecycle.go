package lifecycle

import (
	"context"

	impl "github.com/veynu/nodus/internal/lifecycle"
	"github.com/veynu/nodus/internal/utils"
)

type Lifecycle = impl.Lifecycle
type CloseFunc = utils.CloseFunc
type Dependency = impl.Dependency

var (
	ErrReentrant  = impl.ErrReentrant
	ErrClosed     = impl.ErrClosed
	ErrCycle      = impl.ErrCycle
	ErrDependency = impl.ErrDependency
)

func New(parent context.Context) *Lifecycle { return impl.New(parent) }
func InCallback() bool                      { return utils.InCallback() }
