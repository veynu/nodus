package nodus

import (
	"reflect"

	"github.com/veynu/nodus/internal/core"
)

type (
	Context      = core.Context
	Selector     = core.Selector
	Options      = core.Options
	RunOptions   = core.RunOptions
	ErrorHandler = core.ErrorHandler
)

func New(options ...Options) *Context { return core.New(options...) }

func SelectService[T any](name ...string) Selector {
	s := Selector{Service: reflect.TypeFor[T]()}

	if len(name) > 1 {
		panic("nodus: use one service selector per alias")
	}

	if len(name) == 1 {
		s.Name = name[0]
	}

	return s
}

func SelectEvent[T any]() Selector { return Selector{Event: reflect.TypeFor[T]()} }
