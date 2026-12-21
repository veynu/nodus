package core

import (
	"reflect"
	"slices"

	"github.com/veynu/nodus/internal/event"
	"github.com/veynu/nodus/internal/key"
	"github.com/veynu/nodus/internal/lifecycle"
	"github.com/veynu/nodus/internal/scope"
	"github.com/veynu/nodus/internal/service"
)

type life = lifecycle.Lifecycle
type services = service.Services
type events = event.Events
type store = key.Store

type Context struct {
	*life
	*services
	*events
	*store
	registry *scope.Registry
	handler  ErrorHandler
}

func New(options ...Options) *Context {
	var o Options
	if len(options) > 0 {
		o = options[0]
	}
	l := lifecycle.New(o.Context)
	r := new(scope.Registry)
	return &Context{l, service.New(l, r), event.New(l, r), new(store), r, o.ErrorHandler}
}

func (c *Context) Fork() *Context {
	l := c.life.Child()
	return &Context{l, service.New(l, c.registry), event.New(l, c.registry), c.store, c.registry, c.handler}
}

func (c *Context) Branch() *Context {
	l := c.life.Child()
	r := new(scope.Registry)
	return &Context{l, service.New(l, r), event.New(l, r), new(store), r, c.handler}
}

func (c *Context) With[T any](k key.Key[T], value T) *Context {
	v := *c
	v.store = c.store.With(k, value)
	return &v
}

type Selector struct {
	Service reflect.Type
	Event   reflect.Type
	Name    string
}

func (c *Context) Join(other *Context, selectors ...Selector) error {
	if !c.Active() || !other.Active() {
		return lifecycle.ErrClosed
	}
	return c.registry.Join(other.registry, c.life, func(e *scope.Entry) bool {
		return len(selectors) == 0 || slices.ContainsFunc(selectors, func(s Selector) bool {
			if e.Dependency == nil {
				return s.Event == e.Type
			}
			return s.Event == nil && (s.Service == nil || s.Service == e.Type) && (s.Name == "" || slices.Contains(e.Names, s.Name))
		})
	})
}
