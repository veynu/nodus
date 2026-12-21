package nodus

import (
	"errors"
	"io"
	"iter"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/veynu/nodus/internal/lifecycle"
	"github.com/veynu/nodus/internal/registry"
)

type services struct {
	owner     *lifecycle.Lifecycle
	registry  *registry.Registry
	selection *selection
	previous  *registry.Entry
	importing bool
}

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
	} else if e.Contract != q.contract || q.instance != "" && q.instance != e.Instance {
		return nil, false
	}

	if len(names) > 0 && !slices.ContainsFunc(names, func(name string) bool { return slices.Contains(e.Names, name) }) {
		return nil, false
	}

	return e.Value.(*provider), true
}

func (s *services) Service(contract Contract, instance ...string) *services {
	q := &selection{contract: contract}
	if len(instance) == 1 && strings.TrimSpace(instance[0]) != "" && utf8.ValidString(instance[0]) {
		q.instance = instance[0]
	} else if len(instance) != 0 {
		q.contract = Contract{}
	}

	view := *s
	view.selection = q

	return &view
}

func (s *services) Changes[T any]() <-chan struct{} {
	return s.registry.Changes(reflect.TypeFor[T]())
}

func (s *services) Export[T any]() iter.Seq[Descriptor] {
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

func (s *services) Import[T any](d Descriptor, proxy T) (io.Closer, error) {
	if !d.Contract.Valid() || strings.TrimSpace(d.Instance) == "" || !utf8.ValidString(d.Instance) {
		return nil, errors.New("invalid provider descriptor")
	}

	if q := s.selection; q != nil && (q.contract != d.Contract || q.instance != "" && q.instance != d.Instance) {
		return nil, errors.New("provider descriptor does not match selection")
	}

	target := *s
	target.selection = &selection{contract: d.Contract, instance: d.Instance}
	target.importing = true

	return target.Provide[T](proxy, Channel{Names: d.Names, Priority: d.Priority})
}
