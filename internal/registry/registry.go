package registry

import (
	"errors"
	"maps"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/veynu/nodus/internal/lifecycle"
)

type snapshot struct {
	providers map[reflect.Type][]*Entry
	listeners map[reflect.Type][]*Entry
}

func (s *snapshot) edit(providers, listeners bool) *snapshot {
	if s == nil {
		return &snapshot{make(map[reflect.Type][]*Entry), make(map[reflect.Type][]*Entry)}
	}

	next := *s
	if providers {
		next.providers = maps.Clone(s.providers)
	}

	if listeners {
		next.listeners = maps.Clone(s.listeners)
	}

	return &next
}

func (r *Registry) remove(e *Entry) bool {
	for {
		current := r.data.Load()
		if current == nil {
			return false
		}

		list := current.providers[e.Type]
		if e.Provider == nil {
			list = current.listeners[e.Type]
		}

		i := slices.Index(list, e)
		if i < 0 {
			return false
		}

		next := current.edit(e.Provider != nil, e.Provider == nil)

		index := next.providers
		if e.Provider == nil {
			index = next.listeners
		}

		if len(list) == 1 {
			delete(index, e.Type)
		} else {
			index[e.Type] = slices.Concat(list[:i], list[i+1:])
		}

		if r.data.CompareAndSwap(current, next) {
			if e.Provider != nil {
				if ch, ok := r.changed.LoadAndDelete(e.Type); ok {
					close(ch.(chan struct{}))
				}
			}

			return true
		}
	}
}

type Registry struct {
	imports sync.Mutex
	data    atomic.Pointer[snapshot]
	changed sync.Map
}

func Providers(r *Registry, t reflect.Type) []*Entry {
	if s := r.data.Load(); s != nil {
		return s.providers[t]
	}

	return nil
}

func Listeners(r *Registry, t reflect.Type) []*Entry {
	if s := r.data.Load(); s != nil {
		return s.listeners[t]
	}

	return nil
}

func (r *Registry) Changes(t reflect.Type) <-chan struct{} {
	ch, ok := r.changed.Load(t)
	if !ok {
		ch, _ = r.changed.LoadOrStore(t, make(chan struct{}))
	}

	return ch.(chan struct{})
}

func Add(r *Registry, e, old *Entry) error {
	e.origin = r
	for {
		if !e.Active() {
			return lifecycle.ErrClosed
		}

		current := r.data.Load()
		if e.Provider != nil && e.Contract != nil && current != nil {
			for t, list := range current.providers {
				for _, other := range list {
					if other.Contract == e.Contract && other != old && (t != e.Type || other.Instance == e.Instance) && other.Active() {
						return errors.New("conflicting contract type or provider instance")
					}
				}
			}
		}

		oldIndex := -1

		if old != nil {
			if current != nil {
				oldIndex = slices.Index(current.providers[e.Type], old)
			}

			if oldIndex < 0 || old.origin != r || old.Type != e.Type || old.Provider == nil || !old.Active() {
				return errors.New("invalid service replacement")
			}
		}

		next := current.edit(e.Provider != nil, e.Provider == nil)

		index := next.providers
		if e.Provider == nil {
			index = next.listeners
		}

		list := index[e.Type]

		i := len(list)
		for i > 0 && list[i-1].Priority > e.Priority {
			i--
		}

		switch {
		case oldIndex < 0:
			index[e.Type] = slices.Concat(list[:i], []*Entry{e}, list[i:])
		case oldIndex < i:
			index[e.Type] = slices.Concat(list[:oldIndex], list[oldIndex+1:i], []*Entry{e}, list[i:])
		default:
			index[e.Type] = slices.Concat(list[:i], []*Entry{e}, list[i:oldIndex], list[oldIndex+1:])
		}

		if r.data.CompareAndSwap(current, next) {
			break
		}
	}

	if e.Provider != nil {
		if ch, ok := r.changed.LoadAndDelete(e.Type); ok {
			close(ch.(chan struct{}))
		}
	}

	return nil
}
