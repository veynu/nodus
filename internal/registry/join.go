package registry

import (
	"errors"
	"io"
	"reflect"

	"github.com/veynu/nodus/internal/lifecycle"
)

type batch struct {
	target  *Registry
	owner   *lifecycle.Lifecycle
	entries map[*Entry]bool
	handle  io.Closer
}

func (b *batch) Close() error {
	r := b.target
	r.imports.Lock()
	defer r.imports.Unlock()

	var removed [2]map[reflect.Type]int

	for e := range b.entries {
		value, _ := e.imports.Load(r)
		owners, _ := value.(map[*lifecycle.Lifecycle]*batch)

		b.entries[e] = false
		if owners[b.owner] == b {
			delete(owners, b.owner)

			if len(owners) == 0 {
				e.imports.Delete(r)
				b.entries[e] = true

				domain := 0
				if e.Provider == nil {
					domain = 1
				}

				if removed[domain] == nil {
					removed[domain] = make(map[reflect.Type]int)
				}

				removed[domain][e.Type]++
			}
		}
	}

	if removed[0] != nil || removed[1] != nil {
		for {
			current := r.data.Load()

			next := current.edit(removed[0] != nil, removed[1] != nil)
			for domain, index := range []map[reflect.Type][]*Entry{next.providers, next.listeners} {
				for t, count := range removed[domain] {
					list := index[t]
					if len(list) == count {
						delete(index, t)

						continue
					}

					keep := make([]*Entry, 0, len(list)-count)
					for _, e := range list {
						if !b.entries[e] {
							keep = append(keep, e)
						}
					}

					index[t] = keep
				}
			}

			if r.data.CompareAndSwap(current, next) {
				for t := range removed[0] {
					if ch, ok := r.changed.LoadAndDelete(t); ok {
						close(ch.(chan struct{}))
					}
				}

				break
			}
		}
	}

	clear(b.entries)

	return nil
}

func Join(r, src *Registry, l *lifecycle.Lifecycle, match func(*Entry) bool) error {
	s := src.data.Load()
	if r == src || s == nil {
		return nil
	}

	r.imports.Lock()

	var cleanup io.Closer

	defer func() {
		r.imports.Unlock()

		if cleanup != nil {
			_ = cleanup.Close()
		}
	}()

	var b *batch

	full := true

	var changed [2]bool

	indexes := [2]map[reflect.Type][]*Entry{s.providers, s.listeners}
	for domain, index := range indexes {
		for _, list := range index {
			for _, e := range list {
				if e.origin == r || !match(e) {
					full = false

					continue
				}

				value, _ := e.imports.Load(r)

				owners, _ := value.(map[*lifecycle.Lifecycle]*batch)
				if !e.Active() || owners[l] != nil {
					full = false

					continue
				}

				first := owners == nil
				if first {
					owners = make(map[*lifecycle.Lifecycle]*batch)
					e.imports.Store(r, owners)

					if !e.Active() {
						e.imports.Delete(r)

						full = false

						continue
					}
				}

				if b == nil {
					b = &batch{target: r, owner: l, entries: make(map[*Entry]bool)}

					var err error

					b.handle, err = l.Register(b)
					if err != nil {
						if first {
							e.imports.Delete(r)
						}

						return err
					}
				}

				b.entries[e] = first
				changed[domain] = changed[domain] || first
				owners[l] = b
			}
		}
	}

	if !changed[0] && !changed[1] {
		return nil
	}

	for {
		current := r.data.Load()

		next := s
		if !full || current != nil && (len(current.providers) != 0 || len(current.listeners) != 0) {
			next = current.edit(changed[0], changed[1])
			for domain, target := range [2]map[reflect.Type][]*Entry{next.providers, next.listeners} {
				if !changed[domain] {
					continue
				}

				for t, list := range indexes[domain] {
					added := 0

					for _, e := range list {
						if b.entries[e] {
							added++
						}
					}

					if added == 0 {
						continue
					}

					local := target[t]
					if len(local) == 0 && added == len(list) {
						target[t] = list

						continue
					}

					merged := make([]*Entry, 0, len(local)+added)

					for _, e := range list {
						if !b.entries[e] {
							continue
						}

						for len(local) > 0 && local[0].Priority <= e.Priority {
							merged = append(merged, local[0])
							local = local[1:]
						}

						merged = append(merged, e)
					}

					target[t] = append(merged, local...)
				}
			}
		}

		if changed[0] && current != nil {
			for e, added := range b.entries {
				if !added || e.Provider == nil || e.Contract == nil {
					continue
				}

				for t, list := range current.providers {
					for _, other := range list {
						if other.Contract != e.Contract || (t == e.Type && other.Instance != e.Instance) || !other.Active() {
							continue
						}

						for item := range b.entries {
							value, _ := item.imports.Load(r)
							owners := value.(map[*lifecycle.Lifecycle]*batch)
							delete(owners, l)

							if len(owners) == 0 {
								item.imports.Delete(r)
							}
						}

						clear(b.entries)
						cleanup = b.handle

						return errors.New("join: conflicting contract type or provider instance")
					}
				}
			}
		}

		if r.data.CompareAndSwap(current, next) {
			break
		}
	}

	for e, added := range b.entries {
		if added && e.Provider != nil {
			if ch, ok := r.changed.LoadAndDelete(e.Type); ok {
				close(ch.(chan struct{}))
			}
		}
	}

	return nil
}
