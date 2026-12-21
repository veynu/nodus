package core

import (
	"reflect"
	"slices"

	"github.com/veynu/nodus/internal/event"
	"github.com/veynu/nodus/internal/key"
	"github.com/veynu/nodus/internal/lifecycle"
	"github.com/veynu/nodus/internal/registry"
	"github.com/veynu/nodus/internal/service"
)

type (
	life     = lifecycle.Lifecycle
	services = service.Services
	events   = event.Events
	store    = key.Store
)

type Context struct {
	*life
	*services
	*events
	*store
	registry *registry.Registry
	handler  ErrorHandler
	observer *registry.Registry
}

func New(options ...Options) *Context {
	var o Options
	if len(options) > 0 {
		o = options[0]
	}

	l := lifecycle.New(o.Context)
	r := new(registry.Registry)
	c := &Context{l, service.New(l, r), event.New(l, r), new(store), r, o.ErrorHandler, nil}
	lifecycle.Observe(l, c.notifyLifecycle)

	return c
}

func (c *Context) Lifecycle() *lifecycle.Lifecycle { return c.life }

func (c *Context) Fork() *Context {
	l := c.Child()
	child := &Context{l, service.New(l, c.registry), event.New(l, c.registry), c.store, c.registry, c.handler, c.observer}
	lifecycle.Observe(l, child.notifyLifecycle)

	return child
}

func (c *Context) Branch() *Context {
	l := c.Child()
	r := new(registry.Registry)
	child := &Context{l, service.New(l, r), event.New(l, r), new(store), r, c.handler, c.registry}
	lifecycle.Observe(l, child.notifyLifecycle)

	return child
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

	return registry.Join(c.registry, other.registry, c.life, func(e *registry.Entry) bool {
		return len(selectors) == 0 || slices.ContainsFunc(selectors, func(s Selector) bool {
			if e.Provider == nil {
				return s.Event == e.Type
			}

			return s.Event == nil && (s.Service == nil || s.Service == e.Type) && (s.Name == "" || slices.Contains(e.Names, s.Name))
		})
	})
}

func Notify[T any](c *Context, makeEvent func() T) {
	event.Notify(c.registry, c.observer, makeEvent)
}

func (c *Context) notifyLifecycle(cause error) func(error) {
	observed := func(t reflect.Type) bool {
		return len(registry.Listeners(c.registry, t)) > 0 || c.observer != nil && len(registry.Listeners(c.observer, t)) > 0
	}

	hasClosing := observed(reflect.TypeFor[*lifecycle.ClosingEvent]())
	if !hasClosing && !observed(reflect.TypeFor[*lifecycle.ClosedEvent]()) {
		return nil
	}

	finish := func(err error) {
		Notify(c, func() *lifecycle.ClosedEvent { return &lifecycle.ClosedEvent{Source: c.life, Cause: cause, Err: err} })
	}
	if !hasClosing {
		return finish
	}

	go func() {
		Notify(c, func() *lifecycle.ClosingEvent { return &lifecycle.ClosingEvent{Source: c.life, Cause: cause} })
		<-c.Closed()
		finish(c.Close())
	}()

	return nil
}

func (c *Context) Set[T any](k key.Key[T], v T) {
	old, ok := key.Swap(c.store, k, v)
	event.Notify(c.registry, nil, func() *key.ChangeEvent[T] {
		return &key.ChangeEvent[T]{Source: c.store, Key: k, Previous: old, Present: ok, Value: v}
	})
}
