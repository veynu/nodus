package registry

import (
	"io"
	"reflect"
	"sync"

	"github.com/veynu/nodus/internal/lifecycle"
)

type Provider struct {
	Contract any
	Instance string
	Names    []string
}

type Entry struct {
	Type     reflect.Type
	Priority uint8
	Value    any
	*Provider

	*lifecycle.Registration
	origin  *Registry
	imports sync.Map
}

func (e *Entry) Remove() bool {
	e.origin.mu.Lock()
	removed := e.origin.remove(e)
	e.origin.mu.Unlock()
	e.imports.Range(func(key, _ any) bool {
		r := key.(*Registry)
		r.mu.Lock()

		value, ok := e.imports.LoadAndDelete(r)
		if !ok {
			r.mu.Unlock()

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
		r.mu.Unlock()

		for _, h := range empty {
			_ = h.Close()
		}

		return true
	})

	return removed
}
