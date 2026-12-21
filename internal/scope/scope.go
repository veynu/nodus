package scope

import (
	"io"
	"reflect"
	"sync"
	"sync/atomic"

	"github.com/veynu/nodus/internal/lifecycle"
)

type Entry struct {
	Type       reflect.Type
	Value      any
	Names      []string
	Priority   uint8
	Owner      *lifecycle.Lifecycle
	Dependency *lifecycle.Dependency

	removed      atomic.Bool
	registration io.Closer
	origin       *Registry
	imports      sync.Map
}

func (e *Entry) Active() bool { return !e.removed.Load() && e.Owner.Active() }

func (e *Entry) Require(consumer *lifecycle.Lifecycle) error {
	if e.removed.Load() {
		return lifecycle.ErrClosed
	}
	return e.Dependency.Require(consumer)
}

func (e *Entry) Close() error {
	if err := e.registration.Close(); err != nil {
		return err
	}
	if e.Dependency != nil {
		return e.Dependency.Close()
	}
	return nil
}

func (e *Entry) Claim() bool {
	if e.removed.Swap(true) {
		return false
	}
	e.origin.remove(e)
	e.imports.Range(func(key, _ any) bool {
		r := key.(*Registry)
		r.imports.Lock()
		value, ok := e.imports.LoadAndDelete(r)
		if !ok {
			r.imports.Unlock()
			return true
		}
		owners := value.(map[*lifecycle.Lifecycle]*batch)
		r.remove(e)
		var empty []io.Closer
		for _, b := range owners {
			delete(b.entries, e)
			if len(b.entries) == 0 {
				empty = append(empty, b.handle)
			}
		}
		r.imports.Unlock()
		for _, h := range empty {
			h.Close()
		}
		return true
	})
	return true
}
