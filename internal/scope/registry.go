package scope

import (
	"errors"
	"io"
	"maps"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/veynu/nodus/internal/lifecycle"
	"github.com/veynu/nodus/internal/utils"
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

func (r *Registry) remove(e *Entry) {
	for {
		current := r.data.Load()
		if current == nil {
			return
		}
		list := current.providers[e.Type]
		if e.Dependency == nil {
			list = current.listeners[e.Type]
		}
		i := slices.Index(list, e)
		if i < 0 {
			return
		}
		next := current.edit(e.Dependency != nil, e.Dependency == nil)
		index := next.providers
		if e.Dependency == nil {
			index = next.listeners
		}
		if len(list) == 1 {
			delete(index, e.Type)
		} else {
			next := make([]*Entry, len(list)-1)
			copy(next, list[:i])
			copy(next[i:], list[i+1:])
			index[e.Type] = next
		}
		if r.data.CompareAndSwap(current, next) {
			if e.Dependency != nil {
				if ch, ok := r.changed.LoadAndDelete(e.Type); ok {
					close(ch.(chan struct{}))
				}
			}
			return
		}
	}
}

type Registry struct {
	imports sync.Mutex
	data    atomic.Pointer[snapshot]
	changed sync.Map
}

func (r *Registry) Providers(t reflect.Type) []*Entry {
	if s := r.data.Load(); s != nil {
		return s.providers[t]
	}
	return nil
}

func (r *Registry) Listeners(t reflect.Type) []*Entry {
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

func (r *Registry) Add(e, old *Entry, conflicts func(*Entry) bool) (io.Closer, error) {
	if !e.Owner.Begin() {
		return nil, lifecycle.ErrClosed
	}
	e.origin = r
	var err error
	e.registration, err = e.Owner.Register(utils.CloseFunc(func() error {
		e.Claim()
		return nil
	}))
	if err != nil {
		e.Owner.End()
		return nil, err
	}
	for {
		current := r.data.Load()
		if conflicts != nil && current != nil && slices.ContainsFunc(current.providers[e.Type], conflicts) {
			e.registration.Close()
			e.Owner.End()
			return nil, errors.New("provider instance already registered")
		}
		oldIndex := -1
		if old != nil {
			if current != nil {
				oldIndex = slices.Index(current.providers[e.Type], old)
			}
			if oldIndex < 0 || old.origin != r || old.Owner != e.Owner || old.Type != e.Type || old.Dependency == nil || !old.Active() {
				e.registration.Close()
				e.Owner.End()
				return nil, errors.New("invalid service replacement")
			}
		}
		next := current.edit(e.Dependency != nil, e.Dependency == nil)
		index := next.providers
		if e.Dependency == nil {
			index = next.listeners
		}
		list := index[e.Type]
		i := len(list)
		for i > 0 && list[i-1].Priority > e.Priority {
			i--
		}
		size := len(list)
		if oldIndex < 0 {
			size++
		}
		updated := make([]*Entry, size)
		switch {
		case oldIndex < 0:
			copy(updated, list[:i])
			updated[i] = e
			copy(updated[i+1:], list[i:])
		case oldIndex < i:
			copy(updated, list[:oldIndex])
			copy(updated[oldIndex:], list[oldIndex+1:i])
			updated[i-1] = e
			copy(updated[i:], list[i:])
		default:
			copy(updated, list[:i])
			updated[i] = e
			copy(updated[i+1:], list[i:oldIndex])
			copy(updated[oldIndex+1:], list[oldIndex+1:])
		}
		index[e.Type] = updated
		if r.data.CompareAndSwap(current, next) {
			break
		}
	}
	if e.Dependency != nil {
		if ch, ok := r.changed.LoadAndDelete(e.Type); ok {
			close(ch.(chan struct{}))
		}
	}
	e.Owner.End()
	if old != nil {
		return e, old.Close()
	}
	return e, nil
}
