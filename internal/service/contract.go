package service

import (
	"errors"
	"io"
	"iter"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/veynu/nodus/internal/scope"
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

type binding struct {
	selection
	remote bool
	value  any
}

func (q *selection) Resolve(e *scope.Entry, names []string) (any, bool) {
	if !e.Active() {
		return nil, false
	}
	value := e.Value
	b, bound := value.(*binding)
	if q == nil {
		if bound {
			return nil, false
		}
	} else {
		if !bound || b.contract != q.contract || q.instance != "" && q.instance != b.instance {
			return nil, false
		}
		value = b.value
	}
	if len(names) > 0 && !slices.ContainsFunc(names, func(n string) bool { return slices.Contains(e.Names, n) }) {
		return nil, false
	}
	return value, true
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
		for _, e := range s.registry.Providers(reflect.TypeFor[T]()) {
			if !s.owner.Active() {
				return
			}
			b, ok := e.Value.(*binding)
			if !ok || b.remote || !e.Active() {
				continue
			}
			if q := s.selection; q != nil && (q.contract != b.contract || q.instance != "" && q.instance != b.instance) {
				continue
			}
			if !yield(Descriptor{Contract: b.contract, Instance: b.instance, Names: slices.Clone(e.Names), Priority: 255 - e.Priority}) {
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
	for _, n := range d.Names {
		if !utf8.ValidString(n) {
			return nil, errors.New("invalid provider alias")
		}
	}
	id := selection{contract: d.Contract, instance: d.Instance}
	return s.registry.Add(&scope.Entry{
		Type:       reflect.TypeFor[T](),
		Names:      slices.Clone(d.Names),
		Value:      &binding{selection: id, remote: true, value: proxy},
		Owner:      s.owner,
		Priority:   255 - d.Priority,
		Dependency: s.owner.Dependency(),
	}, nil, func(e *scope.Entry) bool {
		b, ok := e.Value.(*binding)
		return ok && b.selection == id && e.Active()
	})
}
