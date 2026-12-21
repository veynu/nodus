package event

import (
	"reflect"

	"github.com/veynu/nodus/internal/lifecycle"
	"github.com/veynu/nodus/internal/registry"
)

func (e *Events) Emit[T any](value T) error {
	listeners := registry.Listeners(e.r, reflect.TypeFor[T]())
	if len(listeners) == 0 {
		if !e.l.Active() {
			return lifecycle.ErrClosed
		}

		return nil
	}

	if !e.l.Begin() {
		return lifecycle.ErrClosed
	}
	defer e.l.End()

	stop, _ := any(value).(Stoppable)
	for _, entry := range listeners {
		if !e.l.Active() || stop != nil && stop.Stopped() {
			break
		}

		err := func() error {
			if entry.Owner != e.l {
				if !entry.Owner.Begin() {
					return nil
				}
				defer entry.Owner.End()
			}

			if !entry.Active() {
				return nil
			}

			cb := entry.Value.(*listener[T])
			if cb.once && !entry.Revoke() {
				return nil
			}

			return cb.fn(value)
		}()
		if err != nil {
			return err
		}
	}

	return nil
}

func Notify[T any](r, observer *registry.Registry, makeEvent func() T) {
	t := reflect.TypeFor[T]()

	var value T

	ready := false

	var seen map[*registry.Entry]bool
	if observer != nil {
		seen = make(map[*registry.Entry]bool)
	}

	for _, source := range [2]*registry.Registry{r, observer} {
		if source == nil {
			continue
		}

		for _, entry := range registry.Listeners(source, t) {
			if !entry.Active() || seen[entry] {
				continue
			}

			if seen != nil {
				seen[entry] = true
			}

			if !ready {
				value = makeEvent()
				ready = true
			}

			_ = entry.Owner.Do(func() error {
				cb := entry.Value.(*listener[T])
				if cb.once {
					if !entry.Revoke() {
						return nil
					}

					return cb.fn(value)
				}

				if !entry.Active() {
					return nil
				}

				cb.mu.Lock()
				if cb.running {
					cb.pending = append(cb.pending, value)
					cb.mu.Unlock()

					return nil
				}

				cb.running = true
				cb.mu.Unlock()

				next := value
				for {
					_ = cb.fn(next)
					cb.mu.Lock()
					if len(cb.pending) == 0 || !entry.Active() {
						cb.running = false
						cb.pending = nil
						cb.mu.Unlock()

						return nil
					}

					next = cb.pending[0]
					clear(cb.pending[:1])
					cb.pending = cb.pending[1:]
					cb.mu.Unlock()
				}
			})
		}
	}
}
