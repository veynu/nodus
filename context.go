package nodus

import (
	"reflect"
	"slices"

	"github.com/veynu/nodus/internal/event"
	"github.com/veynu/nodus/internal/lifecycle"
	"github.com/veynu/nodus/internal/registry"
)

type (
	life   = lifecycle.Lifecycle
	events = event.Events
)

type Context struct {
	*life
	services
	*events
	*KV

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
	c := &Context{l, services{owner: l, registry: r}, event.New(l, r), new(KV), o.ErrorHandler, nil}
	lifecycle.Observe(l, c.notifyLifecycle)

	return c
}

func (c *Context) Lifecycle() *lifecycle.Lifecycle { return c.life }

func (c *Context) Fork() *Context {
	l := c.Child()
	child := &Context{l, services{owner: l, registry: c.registry}, event.New(l, c.registry), c.KV, c.handler, c.observer}
	lifecycle.Observe(l, child.notifyLifecycle)

	return child
}

func (c *Context) Branch() *Context {
	l := c.Child()
	r := new(registry.Registry)
	child := &Context{l, services{owner: l, registry: r}, event.New(l, r), new(KV), c.handler, c.registry}
	lifecycle.Observe(l, child.notifyLifecycle)

	return child
}

func (c *Context) WithKV(kv *KV) *Context {
	if kv == nil {
		kv = new(KV)
	}

	v := *c
	v.KV = kv

	return &v
}

func (c *Context) With[T any](k Key[T], value T) *Context {
	v := *c
	v.KV = c.KV.With(k, value)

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

func notify[T any](c *Context, makeEvent func() T) {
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
		notify(c, func() *lifecycle.ClosedEvent { return &lifecycle.ClosedEvent{Source: c.life, Cause: cause, Err: err} })
	}
	if !hasClosing {
		return finish
	}

	go func() {
		notify(c, func() *lifecycle.ClosingEvent { return &lifecycle.ClosingEvent{Source: c.life, Cause: cause} })
		<-c.Closed()
		finish(c.Close())
	}()

	return nil
}

func (c *Context) Set[T any](k Key[T], v T) {
	old, ok := c.Swap(k, v)
	event.Notify(c.registry, nil, func() *KeyChangeEvent[T] {
		return &KeyChangeEvent[T]{Source: c.KV, Key: k, Previous: old, Present: ok, Value: v}
	})
}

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
