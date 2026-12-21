# nodus

[![CI](https://github.com/veynu/nodus/actions/workflows/ci.yml/badge.svg)](https://github.com/veynu/nodus/actions/workflows/ci.yml) [![CodeQL](https://github.com/veynu/nodus/actions/workflows/codeql.yml/badge.svg)](https://github.com/veynu/nodus/actions/workflows/codeql.yml) [![Release](https://github.com/veynu/nodus/actions/workflows/release.yml/badge.svg)](https://github.com/veynu/nodus/actions/workflows/release.yml) [![Ask DeepWiki](https://deepwiki.com/badge.svg)](https://deepwiki.com/veynu/nodus) [![Go Reference](https://pkg.go.dev/badge/github.com/veynu/nodus.svg)](https://pkg.go.dev/github.com/veynu/nodus) [![Go Version](https://img.shields.io/github/go-mod/go-version/veynu/nodus)](go.mod) [![License](https://img.shields.io/github/license/veynu/nodus)](LICENSE) [![Latest Release](https://img.shields.io/github/v/release/veynu/nodus)](https://github.com/veynu/nodus/releases)

[English](README.md) | 简体中文

> 以可组合的 Go 原语管理 context 组合, 资源归属, 依赖生命周期, 类型化服务注册表与事件派发

## 环境要求

Go 1.27 或更高版本

## 快速开始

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

`Context` 内嵌了生命周期, 服务, 事件与键值存储视图, 同一个句柄就能注册提供者, 监听事件, 读取键值

## Context

`nodus.New` 以 `context.Background` 为父创建根 context, 传入 `Options.Context` 时改用该上下文

- `Fork` 返回共享父级注册表与键值存储的子生命周期
- `Branch` 返回拥有独立注册表与键值存储的子生命周期, 与父级隔离
- `With` 返回带一层额外键值覆盖的副本, 不修改接收者
- `Join` 按给定选择器从另一个 context 导入条目, 接收方生命周期结束时一并移除
- `Run` 启动子 context 并在其中调用 `fn`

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

启用 `Restart` 时, 以 `*service.Unavailable` 失败的运行会等待匹配的提供者并重新开始; 被 `lifecycle.ErrDependency` 终止的运行同样会重启. 返回的 closer 用于关闭整次运行

## 生命周期

每个 context 都是生命周期树上的一个节点. 关闭时先停止子节点, 再执行 `BeforeCleanup` 注册的钩子, 然后按逆序关闭已注册资源, 最终由 `Close` 汇总返回错误

- `Go` 启动 goroutine, 返回错误时停止生命周期
- `Do` 在函数执行期间保持生命周期开启
- `Initialize` 为按需创建的资源返回 closer
- `lifecycle.InCallback` 报告调用方是否位于生命周期回调内, 在回调中等待关闭会死锁
- 失败以 `lifecycle.ErrClosed`, `ErrCycle`, `ErrDependency` 呈现

## 服务

提供者以类型为键, 可选用 `service.Contract` 限定作用域, 并按别名与优先级选中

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

- `Get` 返回优先级最高的匹配, `All` 遍历全部匹配
- `Require` 登记对提供者生命周期的依赖, 无匹配时返回 `*service.Unavailable`; `Unavailable.Wait` 会阻塞到提供者出现
- `Replace` 替换同一 context 同一类型下的提供者, 随后关闭旧注册
- `Export` 输出 `service.Descriptor` 序列, `Import` 通过本地代理重新注册其中一个; 导入的提供者标记为 remote, 不能在本地替换

## 事件

```go
type Tick struct{ N int }

closer, err := ctx.Listen(func(t Tick) error {
	fmt.Println("tick", t.N)

	return nil
}, event.Options{Priority: 5, Once: true})

err = ctx.Emit(Tick{N: 1})
```

监听器按优先级顺序执行, 首个错误即中止派发. 值实现 `event.Stoppable` 且 `Stopped` 返回 true 时提前中止. 内部通知 (键值变更, 提供者变更, 插件状态切换, 生命周期关闭) 走同一套注册表派发, 其返回的错误会被丢弃

## 键值

```go
timeout := key.New[time.Duration]("app", "timeout")

ctx.Set(timeout, 5*time.Second)
value, ok := ctx.Lookup(timeout)
value = ctx.LookupOr(timeout, time.Second)
```

存储基于 `sync.Map`, `With` 在当前存储之上叠加一层. `Set` 向匹配的监听器发布 `key.ChangeEvent[T]`

## 插件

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

每个启用的插件运行在独立 fork 的 context 上, 因此禁用会关闭它注册的一切. `Restart` 重新启用插件, `Unregister` 移除注册, `Names` 列出注册项, `Disabler` 提供在插件 context 关闭前执行的清理. 注册, 激活, 停用, 失败, 注销等切换会以 `plugin.ChangeEvent` 在宿主 context 上发出
