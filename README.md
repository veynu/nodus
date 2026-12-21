# nodus

[![CI](https://github.com/veynu/nodus/actions/workflows/ci.yml/badge.svg)](https://github.com/veynu/nodus/actions/workflows/ci.yml) [![CodeQL](https://github.com/veynu/nodus/actions/workflows/codeql.yml/badge.svg)](https://github.com/veynu/nodus/actions/workflows/codeql.yml) [![Release](https://github.com/veynu/nodus/actions/workflows/release.yml/badge.svg)](https://github.com/veynu/nodus/actions/workflows/release.yml) [![Ask DeepWiki](https://deepwiki.com/badge.svg)](https://deepwiki.com/veynu/nodus) [![Go Reference](https://pkg.go.dev/badge/github.com/veynu/nodus.svg)](https://pkg.go.dev/github.com/veynu/nodus) [![Go Version](https://img.shields.io/github/go-mod/go-version/veynu/nodus)](go.mod) [![License](https://img.shields.io/github/license/veynu/nodus)](LICENSE) [![Latest Release](https://img.shields.io/github/v/release/veynu/nodus)](https://github.com/veynu/nodus/releases)

English | [简体中文](README.zh-CN.md)

> Manage context composition, resource ownership, dependency lifecycles, typed service registries, and event dispatch through composable Go primitives

## Requirements

Go 1.27 or newer

## Quick start

```go
package main

import (
	"fmt"

	"github.com/veynu/nodus"
	"github.com/veynu/nodus/key"
)

type Greeter interface{ Greet() string }

type English struct{}

func (English) Greet() string { return "hello" }

func main() {
	ctx := nodus.New()

	if _, err := ctx.Provide[Greeter](English{}); err != nil {
		panic(err)
	}

	name := key.New[string]("demo", "name")
	ctx.Set(name, "world")

	if _, err := ctx.Listen(func(ev *key.ChangeEvent[string]) error {
		fmt.Printf("%s -> %q\n", ev.Key.Name(), ev.Value)

		return nil
	}); err != nil {
		panic(err)
	}

	greeter, err := ctx.Require[Greeter]()
	if err != nil {
		panic(err)
	}

	fmt.Println(greeter.Greet(), ctx.LookupOr(name, "stranger"))

	ctx.Set(name, "nodus")

	if err := ctx.Close(); err != nil {
		panic(err)
	}
}
```

`Context` embeds the lifecycle, service, event and key-store views, so the same handle registers providers, listens to events and reads keys.

## Contexts

`nodus.New` builds a root context on top of `context.Background`, or on top of `Options.Context` when supplied.

- `Fork` returns a child lifecycle that shares the parent registry and key store.
- `Branch` returns a child lifecycle with its own registry and key store, isolated from the parent.
- `With` returns a copy carrying one extra key-value overlay and leaves the receiver untouched.
- `Join` imports entries matching the given selectors from another context; they are dropped when the receiving lifecycle closes.
- `Run` boots a child context and calls `fn` inside it.

```go
host, err := ctx.Run(func(c *nodus.Context) error {
	greeter, err := c.Require[Greeter]()
	if err != nil {
		return err
	}

	c.Listen(func(string) error {
		fmt.Println(greeter.Greet())

		return nil
	})

	<-c.Done()

	return nil
}, nodus.RunOptions{Restart: true})
```

With `Restart` enabled, a run that fails with `*service.Unavailable` waits for a matching provider and starts again; a run killed by `lifecycle.ErrDependency` is restarted as well. The returned closer shuts the whole run down.

## Lifecycle

Every context is a node in a lifecycle tree. Shutdown stops children first, then runs hooks added with `BeforeCleanup`, then closes registered resources in reverse order, and finally returns the joined errors from `Close`.

- `Go` starts a goroutine and stops the lifecycle when it returns an error.
- `Do` runs a function while the lifecycle is kept open.
- `Initialize` yields a closer for a resource created on demand.
- `lifecycle.InCallback` reports whether the caller is inside a lifecycle callback, where waiting on shutdown would deadlock.
- Failures surface as `lifecycle.ErrClosed`, `ErrCycle` and `ErrDependency`.

## Services

Providers are keyed by type, optionally scoped by `service.Contract` and selected by alias and priority.

```go
_, err := ctx.Provide[Greeter](English{})

value, ok := ctx.Get[Greeter]()
value, err := ctx.Require[Greeter]("formal")

contract := service.Contract{Namespace: "app", Name: "greeter", Version: 1}
_, err = ctx.Service(contract).Provide[Greeter](English{}, service.Options{
	Names:    []string{"formal", "casual"},
	Priority: 10,
})
```

- `Get` returns the highest-priority match, `All` iterates every match.
- `Require` records a dependency on the provider's lifecycle and returns `*service.Unavailable` when nothing matches; `Unavailable.Wait` blocks until a provider appears.
- `Replace` swaps a provider that belongs to the same context and type, then closes the previous registration.
- `Export` streams `service.Descriptor` values and `Import` re-registers one behind a local proxy; imported providers are marked remote and cannot be replaced locally.

## Events

```go
type Tick struct{ N int }

closer, err := ctx.Listen(func(t Tick) error {
	fmt.Println("tick", t.N)

	return nil
}, event.Options{Priority: 5, Once: true})

err = ctx.Emit(Tick{N: 1})
```

Listeners run in priority order and the first error aborts the dispatch. A value implementing `event.Stoppable` stops the dispatch as soon as `Stopped` reports true. Internal notifications (key changes, provider changes, plugin transitions and lifecycle close) are delivered through the same registry, and the errors they return are discarded.

## Keys

```go
timeout := key.New[time.Duration]("app", "timeout")

ctx.Set(timeout, 5*time.Second)
value, ok := ctx.Lookup(timeout)
value = ctx.LookupOr(timeout, time.Second)
```

The store is backed by `sync.Map` and `With` layers an overlay over the current store. `Set` publishes `key.ChangeEvent[T]` to matching listeners.

## Plugins

```go
m := plugin.New(ctx)

err := m.RegisterFactory("greeter", func() plugin.Plugin {
	return plugin.Func(func(c *nodus.Context) error {
		_, err := c.Provide[Greeter](English{})

		return err
	})
})

err = m.Enable("greeter")
state, ok := m.State("greeter")
```

Each enabled plugin runs in its own forked context, so disabling it closes everything it registered. `Restart` re-enables a plugin, `Unregister` removes it, `Names` lists registrations and `Disabler` adds cleanup that runs before the plugin context closes. Register, activate, deactivate, fail and unregister transitions are emitted as `plugin.ChangeEvent` on the host context.
