package nodus

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"reflect"
	"slices"
	"sync/atomic"
	"unicode/utf8"

	"github.com/veynu/nodus/internal/event"
	"github.com/veynu/nodus/internal/lifecycle"
	"github.com/veynu/nodus/internal/registry"
)

type Identity struct {
	Type reflect.Type
	Descriptor
	Source *lifecycle.Lifecycle
	Remote bool
}

type ServiceChangeKind uint8

const (
	ServiceRegistered ServiceChangeKind = iota + 1
	ServiceReplaced
	ServiceUnregistered
)

type ServiceChangeEvent struct {
	Kind              ServiceChangeKind
	Previous, Current *Identity
	Cause             error
}

type provider struct {
	entry      registry.Entry
	index      registry.Provider
	value      any
	remote     bool
	aliases    int
	dependency *lifecycle.Dependency
}

type Channel struct {
	Names    []string
	Priority uint8
}

func (p *provider) Close() error { return p.entry.Close() }

func (s *services) Provide[T any](value T, options ...Channel) (io.Closer, error) {
	var o Channel
	if len(options) > 0 {
		o = options[0]
	}

	t := reflect.TypeFor[T]()
	p := &provider{value: value, remote: s.importing, aliases: len(o.Names), dependency: s.owner.Dependency()}
	e := &p.entry
	e.Type, e.Value, e.Provider, e.Priority = t, p, &p.index, 255-o.Priority

	if q := s.selection; q != nil {
		if !q.contract.Valid() || q.instance != "" && !s.importing && s.previous == nil {
			return nil, errors.New("publishing requires a valid contract without an instance filter")
		}

		for _, n := range o.Names {
			if !utf8.ValidString(n) {
				return nil, errors.New("invalid provider alias")
			}
		}

		e.Contract = q.contract
		if s.importing {
			e.Instance = q.instance
		}
	}

	e.Names = make([]string, len(o.Names), len(o.Names)+2)
	copy(e.Names, o.Names)

	for _, typ := range []reflect.Type{t, reflect.TypeOf(value)} {
		if typ == nil {
			continue
		}

		for typ.Kind() == reflect.Pointer && typ.Name() == "" {
			typ = typ.Elem()
		}

		if n := typ.Name(); n != "" && !slices.Contains(e.Names, n) {
			e.Names = append(e.Names, n)
		}
	}

	if !s.importing {
		e.Instance = rand.Text()
	}

	identity := func(entry *registry.Entry) *Identity {
		contract, _ := entry.Contract.(Contract)
		info := entry.Value.(*provider)

		return &Identity{
			Type: entry.Type, Source: entry.Owner, Remote: info.remote,
			Descriptor: Descriptor{Contract: contract, Instance: entry.Instance, Names: slices.Clone(entry.Names[:info.aliases]), Priority: 255 - entry.Priority},
		}
	}

	r := s.registry
	if !s.owner.Begin() {
		return nil, lifecycle.ErrClosed
	}

	var (
		ready      atomic.Bool
		removed    bool
		removalErr error
	)

	finish := func() {
		if ready.Swap(true) {
			event.Notify(r, nil, func() *ServiceChangeEvent {
				if removalErr == nil {
					removalErr = context.Cause(e.Owner)
				}

				return &ServiceChangeEvent{Kind: ServiceUnregistered, Previous: identity(e), Cause: removalErr}
			})
		}
	}
	e.Registration = lifecycle.RegisterPending(s.owner, lifecycle.CloseFunc(func() error {
		removed = e.Remove()

		return p.dependency.Close()
	}), func(err error) {
		if removed {
			removalErr = err

			finish()
		}
	})
	err := registry.Add(r, e, s.previous)
	s.owner.End()

	if err != nil {
		_ = e.Close()

		return nil, err
	}

	previous := s.previous
	if previous != nil {
		err = previous.Close()
	}

	defer finish()

	event.Notify(r, nil, func() *ServiceChangeEvent {
		if previous != nil {
			return &ServiceChangeEvent{Kind: ServiceReplaced, Previous: identity(previous), Current: identity(e), Cause: err}
		}

		return &ServiceChangeEvent{Kind: ServiceRegistered, Current: identity(e)}
	})

	return p, err
}

func (s *services) Replace[T any](old io.Closer, value T, options ...Channel) (io.Closer, error) {
	p, ok := old.(*provider)
	if !ok || p == nil {
		return nil, errors.New("invalid service registration")
	}

	previous := &p.entry
	if previous.Owner != s.owner || previous.Type != reflect.TypeFor[T]() {
		return nil, errors.New("invalid service registration")
	}

	if _, ok := s.selection.Resolve(previous, nil); !ok {
		return nil, errors.New("service registration does not match selection")
	}

	if p.remote {
		return nil, errors.New("remote providers are owned by the importing connection")
	}

	target := *s
	target.previous = previous

	return target.Provide[T](value, options...)
}
