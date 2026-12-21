package nodus

import "github.com/veynu/nodus/internal/core"

type Context = core.Context
type Selector = core.Selector
type Options = core.Options
type RunOptions = core.RunOptions
type ErrorHandler = core.ErrorHandler

func New(options ...Options) *Context { return core.New(options...) }
