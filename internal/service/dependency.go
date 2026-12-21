package service

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"

	"github.com/veynu/nodus/internal/lifecycle"
	"github.com/veynu/nodus/internal/registry"
)

var ErrUnavailable = errors.New("service unavailable")

type Unavailable struct {
	Type      reflect.Type
	registry  *registry.Registry
	names     []string
	selection *selection
}

func (u *Unavailable) Error() string {
	if q := u.selection; q != nil {
		return fmt.Sprintf("%s: %s/%s v%d (%v)", ErrUnavailable, q.contract.Namespace, q.contract.Name, q.contract.Version, u.Type)
	}

	return fmt.Sprintf("%s: %v", ErrUnavailable, u.Type)
}

func (u *Unavailable) Unwrap() error { return ErrUnavailable }

func (u *Unavailable) Wait(ctx context.Context) error {
	for {
		changed := u.registry.Changes(u.Type)
		for _, e := range registry.Providers(u.registry, u.Type) {
			if _, ok := u.selection.Resolve(e, u.names); ok {
				return nil
			}
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-changed:
		}
	}
}

func (s *Services) Require[T any](names ...string) (T, error) {
	var zero T

	t := reflect.TypeFor[T]()

	if !s.owner.Active() {
		return zero, lifecycle.ErrClosed
	}

	if s.selection != nil && !s.selection.contract.Valid() {
		return zero, errors.New("invalid service contract or instance")
	}

	for _, e := range registry.Providers(s.registry, t) {
		p, ok := s.selection.Resolve(e, names)
		if !ok {
			continue
		}

		if err := p.dependency.Require(s.owner); err != nil {
			if errors.Is(err, lifecycle.ErrClosed) {
				continue
			}

			return zero, err
		}

		v, _ := p.value.(T)

		return v, nil
	}

	if !s.owner.Active() {
		return zero, lifecycle.ErrClosed
	}

	return zero, &Unavailable{t, s.registry, slices.Clone(names), s.selection}
}
