package plugin

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strconv"
	"sync/atomic"

	"github.com/parquet-go/bitpack/unsafecast"

	"github.com/veynu/nodus/internal/core"
	"github.com/veynu/nodus/internal/lifecycle"
	"github.com/veynu/nodus/internal/utils"
)

type stateError struct {
	name, reason string
}

func (e *stateError) Error() string {
	buf := make([]byte, 0, len("plugin \"\" ")+len(e.name)+len(e.reason))
	buf = append(buf, "plugin "...)
	buf = strconv.AppendQuote(buf, e.name)
	buf = append(buf, ' ')
	buf = append(buf, e.reason...)
	return unsafecast.String(buf)
}

type Manager struct {
	parent   *core.Context
	plugins  atomic.Pointer[registry]
	closeErr error
}

type registry struct {
	entries map[string]*atomic.Pointer[entry]
	done    chan struct{}
}

type entry struct {
	plugin Plugin
	child  *core.Context
	done   chan struct{}
}

func New(parent *core.Context) *Manager {
	m := &Manager{parent: parent}
	m.plugins.Store(&registry{entries: make(map[string]*atomic.Pointer[entry])})
	return m
}

func (m *Manager) Register(name string, plugin Plugin) error {
	if name == "" {
		return errors.New("plugin: name must not be empty")
	}
	if plugin == nil {
		return errors.New("plugin: plugin must not be nil")
	}
	next := &entry{plugin: plugin}
	for {
		r := m.plugins.Load()
		if r == nil {
			return &stateError{name, "is not registered"}
		}
		if r.done != nil {
			return errors.New("plugin: manager is closed")
		}
		if slot := r.entries[name]; slot != nil {
			old := slot.Load()
			if old == nil {
				return errors.New("plugin: manager is closed")
			}
			if old.child != nil || old.done != nil {
				return &stateError{name, "is enabled or transitioning"}
			}
			if slot.CompareAndSwap(old, next) {
				return nil
			}
			continue
		}
		entries := maps.Clone(r.entries)
		entries[name] = new(atomic.Pointer[entry])
		entries[name].Store(next)
		if m.plugins.CompareAndSwap(r, &registry{entries: entries}) {
			return nil
		}
	}
}

func (m *Manager) Enable(name string) error {
	return m.enable(name, false)
}

func (m *Manager) Restart(name string) error {
	return m.enable(name, true)
}

func (m *Manager) enable(name string, restart bool) (err error) {
	r := m.plugins.Load()
	if r == nil {
		return &stateError{name, "is not registered"}
	}
	if r.done != nil {
		return errors.New("plugin: manager is closed")
	}
	slot := r.entries[name]
	if slot == nil {
		return &stateError{name, "is not registered"}
	}
	var busy *entry
	for {
		e := slot.Load()
		switch {
		case e == nil:
			return errors.New("plugin: manager is closed")
		case e.done != nil:
			return &stateError{name, "is transitioning"}
		case !restart && e.child != nil && e.child.Active():
			return nil
		case m.parent == nil:
			return errors.New("plugin: parent context is nil")
		}
		busy = &entry{plugin: e.plugin, child: e.child, done: make(chan struct{})}
		if slot.CompareAndSwap(e, busy) {
			break
		}
	}
	defer close(busy.done)
	var child *core.Context
	keep := false
	defer func() {
		if !keep && child != nil {
			if cleanup := child.Close(); cleanup != nil {
				err = errors.Join(err, fmt.Errorf("plugin %q rollback: %w", name, cleanup))
			}
		}
		if !keep {
			child = nil
		}
		slot.CompareAndSwap(busy, &entry{plugin: busy.plugin, child: child})
	}()
	if old := busy.child; old != nil {
		err = old.Close()
		if restart && err != nil {
			return err
		}
	}
	child = m.parent.Fork()
	next := &entry{plugin: busy.plugin, child: child, done: busy.done}
	if !slot.CompareAndSwap(busy, next) {
		return errors.Join(err, errors.New("plugin: manager is closed"))
	}
	busy = next
	if m.plugins.Load().done != nil {
		return errors.Join(err, errors.New("plugin: manager is closed"))
	}
	if initErr := child.Do(func() error { return busy.plugin.Enable(child) }); initErr != nil {
		if err == nil {
			return initErr
		}
		return errors.Join(err, initErr)
	}
	keep = m.plugins.Load().done == nil && child.Active()
	if !keep {
		return errors.Join(err, errors.New("plugin: closed during enable"))
	}
	return err
}

func (m *Manager) Disable(name string) error {
	r := m.plugins.Load()
	if r == nil {
		return &stateError{name, "is not registered"}
	}
	slot := r.entries[name]
	if slot == nil {
		return &stateError{name, "is not registered"}
	}
	for {
		e := slot.Load()
		if e == nil {
			return nil
		}
		if e.done != nil {
			return &stateError{name, "is transitioning"}
		}
		if e.child == nil || r.done != nil {
			return nil
		}
		busy := &entry{plugin: e.plugin, child: e.child, done: make(chan struct{})}
		if slot.CompareAndSwap(e, busy) {
			defer close(busy.done)
			defer slot.CompareAndSwap(busy, &entry{plugin: e.plugin})
			return e.child.Close()
		}
	}
}

func (m *Manager) Close() error {
	var r *registry
	for {
		r = m.plugins.Load()
		if r == nil {
			m.plugins.CompareAndSwap(nil, &registry{entries: make(map[string]*atomic.Pointer[entry])})
			continue
		}
		if done := r.done; done != nil {
			select {
			case <-done:
				return m.closeErr
			default:
			}
			if utils.InCallback() {
				return lifecycle.ErrReentrant
			}
			<-done
			return m.closeErr
		}
		closed := &registry{entries: r.entries, done: make(chan struct{})}
		if m.plugins.CompareAndSwap(r, closed) {
			r = closed
			break
		}
	}
	children := make(map[string]*core.Context)
	var pending []chan struct{}
	for name, slot := range r.entries {
		e := slot.Swap(nil)
		if e.done != nil {
			pending = append(pending, e.done)
		}
		if e.child != nil {
			children[name] = e.child
			e.child.Stop(context.Canceled)
		}
	}
	finish := func() {
		for _, done := range pending {
			<-done
		}
		var errs []error
		for name, child := range children {
			if err := child.Close(); err != nil {
				errs = append(errs, fmt.Errorf("plugin %q: %w", name, err))
			}
		}
		m.closeErr = errors.Join(errs...)
		close(r.done)
	}
	if utils.InCallback() {
		if len(pending) != 0 {
			go finish()
			return lifecycle.ErrReentrant
		}
		for _, child := range children {
			select {
			case <-child.Closed():
			default:
				go finish()
				return lifecycle.ErrReentrant
			}
		}
	}
	finish()
	return m.closeErr
}
