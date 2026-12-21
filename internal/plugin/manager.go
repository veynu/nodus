package plugin

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/veynu/nodus/internal/core"
	"github.com/veynu/nodus/internal/lifecycle"
)

type Manager struct {
	host    *core.Context
	mu      sync.Mutex
	plugins map[string]*entry
}

type entry struct {
	factory    Factory
	transition State
	child      *core.Context
}

func New(parent *core.Context) *Manager {
	m := &Manager{plugins: make(map[string]*entry)}
	if parent != nil {
		m.host = parent.Fork()
		_, _ = m.host.Register(lifecycle.CloseFunc(func() error {
			m.mu.Lock()
			plugins := m.plugins
			m.plugins = nil
			m.mu.Unlock()

			for name := range plugins {
				core.Notify(m.host, func() *ChangeEvent {
					return &ChangeEvent{Manager: m, Name: name, Kind: Unregistered, Previous: &Snapshot{State: Disabled}, Cause: context.Cause(m.host)}
				})
			}

			return nil
		}))
	}

	return m
}

func (m *Manager) Register(name string, plugin Plugin) error {
	if plugin == nil {
		return errors.New("plugin: plugin must not be nil")
	}

	return m.RegisterFactory(name, func() Plugin { return plugin })
}

func (m *Manager) RegisterFactory(name string, factory Factory) error {
	if name == "" {
		return errors.New("plugin: name must not be empty")
	}

	if factory == nil {
		return errors.New("plugin: factory must not be nil")
	}

	m.mu.Lock()
	if m.host == nil || !m.host.Active() {
		m.mu.Unlock()

		return errors.New("plugin: manager is closed or has no active parent")
	}

	old := m.plugins[name]
	if old != nil && old.transition != 0 {
		m.mu.Unlock()

		return fmt.Errorf("plugin %q is transitioning", name)
	}

	if old != nil && old.child != nil {
		select {
		case <-old.child.Closed():
		default:
			m.mu.Unlock()

			return fmt.Errorf("plugin %q is enabled or transitioning", name)
		}
	}

	m.plugins[name] = &entry{factory: factory}
	m.mu.Unlock()
	core.Notify(m.host, func() *ChangeEvent {
		ev := &ChangeEvent{Manager: m, Name: name, Kind: Registered, Current: &Snapshot{State: Disabled}}
		if old != nil {
			ev.Previous = &Snapshot{State: Disabled}
		}

		return ev
	})

	return nil
}

func (m *Manager) Names() []string {
	m.mu.Lock()
	names := slices.Collect(maps.Keys(m.plugins))
	m.mu.Unlock()
	slices.Sort(names)

	return names
}

func (m *Manager) State(name string) (State, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	e := m.plugins[name]
	if e == nil {
		return Disabled, false
	}

	if e.transition != 0 {
		return e.transition, true
	}

	if e.child == nil {
		return Disabled, true
	}

	if e.child.Active() {
		return Enabled, true
	}

	select {
	case <-e.child.Closed():
		return Disabled, true
	default:
		return Disabling, true
	}
}

func (m *Manager) Enable(name string) error { return m.transition(name, Enabling) }

func (m *Manager) Restart(name string) error { return m.transition(name, Restarting) }

func (m *Manager) Disable(name string) error { return m.transition(name, Disabling) }

func (m *Manager) Unregister(name string) error { return m.transition(name, Unregistering) }

func (m *Manager) transition(name string, action State) (err error) {
	m.mu.Lock()
	if m.host == nil || !m.host.Active() {
		m.mu.Unlock()

		return lifecycle.ErrClosed
	}

	e := m.plugins[name]
	switch {
	case e == nil:
		m.mu.Unlock()

		return fmt.Errorf("plugin %q is not registered", name)
	case e.transition != 0:
		m.mu.Unlock()

		return fmt.Errorf("plugin %q is transitioning", name)
	case action == Enabling && e.child != nil && e.child.Active(), action == Disabling && e.child == nil:
		m.mu.Unlock()

		return nil
	}

	old := e.child
	if old != nil && !old.Active() {
		select {
		case <-old.Closed():
			old = nil
			e.child = nil
		default:
			m.mu.Unlock()

			return fmt.Errorf("plugin %q is transitioning", name)
		}
	}

	if !m.host.Begin() {
		m.mu.Unlock()

		return lifecycle.ErrClosed
	}

	e.transition = action
	m.mu.Unlock()

	var (
		child    *core.Context
		instance Plugin
	)

	keep := false
	defer func() {
		if !keep && child != nil {
			child.Stop(err)

			if cleanup := child.Close(); cleanup != nil {
				err = errors.Join(err, fmt.Errorf("plugin %q rollback: %w", name, cleanup))
			}
		}

		m.mu.Lock()
		e.transition, e.child = 0, nil

		if action == Unregistering {
			delete(m.plugins, name)
		} else if keep {
			e.child = child
		}
		m.mu.Unlock()
		m.host.End()

		if child == nil && action != Unregistering {
			return
		}

		core.Notify(m.host, func() *ChangeEvent {
			ev := &ChangeEvent{Manager: m, Name: name, Err: err}

			switch {
			case keep:
				ev.Kind = Activated
				ev.Previous = &Snapshot{State: Disabled}
				ev.Current = &Snapshot{State: Enabled, Plugin: instance, Context: child}
			case action == Unregistering:
				ev.Kind = Unregistered
				ev.Previous = &Snapshot{State: Disabled}
			default:
				ev.Kind = Failed
				ev.Previous = &Snapshot{State: action, Plugin: instance, Context: child}
				ev.Current = &Snapshot{State: Disabled}
				ev.Cause = context.Cause(child)
			}

			return ev
		})
	}()

	if old != nil {
		if err = old.Close(); err != nil {
			return err
		}
	}

	if action == Disabling || action == Unregistering {
		return nil
	}

	child = m.host.Fork()

	return child.Do(func() error {
		instance = e.factory()
		if instance == nil {
			return errors.New("plugin: factory returned nil")
		}

		enabled := false

		if err := child.BeforeCleanup(func() error {
			if !enabled {
				return nil
			}

			var failure error
			if d, ok := instance.(Disabler); ok {
				failure = d.Disable(child)
			}

			core.Notify(m.host, func() *ChangeEvent {
				return &ChangeEvent{Manager: m, Name: name, Kind: Deactivated, Previous: &Snapshot{State: Enabled, Plugin: instance, Context: child}, Current: &Snapshot{State: Disabled}, Cause: context.Cause(child), Err: failure}
			})

			return failure
		}); err != nil {
			return err
		}

		if err := instance.Enable(child); err != nil {
			return err
		}

		enabled = true

		keep = m.host.Active() && child.Active()
		if !keep {
			return errors.New("plugin: closed during enable")
		}

		return nil
	})
}

func (m *Manager) Stop() {
	if m.host != nil {
		m.host.Stop(context.Canceled)
	}
}

func (m *Manager) Close() error {
	if m.host == nil {
		return nil
	}

	return m.host.Close()
}
