package event

import "reflect"

func (e *Events) Emit[T any](value T) error {
	return e.l.Do(func() error {
		stop, _ := any(value).(Stoppable)
		for _, entry := range e.r.Listeners(reflect.TypeFor[T]()) {
			if !e.l.Active() || stop != nil && stop.Stopped() {
				break
			}
			if !entry.Active() {
				continue
			}
			var handlerErr error
			invoke := func() error {
				cb := entry.Value.(listener[T])
				if cb.once {
					if !entry.Claim() {
						return nil
					}
					entry.Close()
				} else if !entry.Active() {
					return nil
				}
				handlerErr = cb.fn(value)
				return nil
			}
			if entry.Owner == e.l {
				invoke()
			} else {
				entry.Owner.Do(invoke)
			}
			if handlerErr != nil {
				return handlerErr
			}
		}
		return nil
	})
}
