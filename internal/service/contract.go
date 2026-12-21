package service

import (
	"errors"
	"io"
	"iter"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/veynu/nodus/internal/registry"
)

type Contract struct {
	Namespace string
	Name      string
	Version   uint32
}

func (c Contract) Valid() bool {
	return c.Version != 0 && strings.TrimSpace(c.Namespace) != "" && strings.TrimSpace(c.Name) != "" && utf8.ValidString(c.Namespace) && utf8.ValidString(c.Name)
}

type Descriptor struct {
	Contract Contract
	Instance string
	Names    []string
	Priority uint8
}

type selection struct {
	contract Contract
	instance string
}

func (q *selection) Resolve(e *registry.Entry, names []string) (*provider, bool) {
	if !e.Active() {
		return nil, false
	}

	if q == nil {
		if e.Contract != nil {
			return nil, false
		}
	} else {
		if e.Contract != q.contract || q.instance != "" && q.instance != e.Instance {
			return nil, false
		}
	}

	if len(names) == 0 {
		return e.Value.(*provider), true
	}

	for _, name := range names {
		if slices.Contains(e.Names, name) {
			return e.Value.(*provider), true
		}
	}

	return nil, false
}

func (s Services) Service(contract Contract, instance ...string) *Services {
	q := &selection{contract: contract}
	if len(instance) == 1 && strings.TrimSpace(instance[0]) != "" && utf8.ValidString(instance[0]) {
		q.instance = instance[0]
	} else if len(instance) != 0 {
		q.contract = Contract{}
	}

	s.selection = q

	return &s
}

func (s *Services) Changes[T any]() <-chan struct{} {
	return s.registry.Changes(reflect.TypeFor[T]())
}

func (s *Services) Export[T any]() iter.Seq[Descriptor] {
	return func(yield func(Descriptor) bool) {
		for _, e := range registry.Providers(s.registry, reflect.TypeFor[T]()) {
			if !s.owner.Active() {
				return
			}

			contract, ok := e.Contract.(Contract)
			if !ok || !e.Active() {
				continue
			}

			info := e.Value.(*provider)
			if info.remote {
				continue
			}

			if q := s.selection; q != nil && (q.contract != contract || q.instance != "" && q.instance != e.Instance) {
				continue
			}

			if !yield(Descriptor{Contract: contract, Instance: e.Instance, Names: slices.Clone(e.Names[:info.aliases]), Priority: 255 - e.Priority}) {
				return
			}
		}
	}
}

func (s *Services) Import[T any](d Descriptor, proxy T) (io.Closer, error) {
	if !d.Contract.Valid() || strings.TrimSpace(d.Instance) == "" || !utf8.ValidString(d.Instance) {
		return nil, errors.New("invalid provider descriptor")
	}

	if q := s.selection; q != nil && (q.contract != d.Contract || q.instance != "" && q.instance != d.Instance) {
		return nil, errors.New("provider descriptor does not match selection")
	}

	target := *s
	target.selection = &selection{contract: d.Contract, instance: d.Instance}
	target.importing = true

	return target.Provide[T](proxy, Options{Names: d.Names, Priority: d.Priority})
}
