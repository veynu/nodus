package lifecycle

import (
	"errors"
	"maps"
	"sync"
	"sync/atomic"

	"github.com/veynu/nodus/internal/utils"
)

type graph struct {
	sync.Mutex
	next atomic.Pointer[graph]
	rank int
}

func (g *graph) lock() *graph {
	for {
		g.Lock()
		next := g.next.Load()
		if next == nil {
			return g
		}
		g.Unlock()
		g = next
	}
}

type Dependency struct {
	owner   *Lifecycle
	users   map[*Lifecycle]bool
	closing atomic.Bool
	done    chan struct{}
	err     error
}

func (l *Lifecycle) Dependency() *Dependency {
	return &Dependency{owner: l, users: make(map[*Lifecycle]bool), done: make(chan struct{})}
}

func (d *Dependency) Close() error {
	if !d.closing.CompareAndSwap(false, true) {
		done := d.done
		select {
		case <-done:
			return d.err
		default:
		}
		if utils.InCallback() {
			return ErrReentrant
		}
		<-done
		return d.err
	}
	g := d.owner.graph.lock()
	users := make([]*Lifecycle, 0, len(d.users))
	for u := range d.users {
		users = append(users, u)
	}
	g.Unlock()
	for _, u := range users {
		u.Stop(ErrDependency)
	}
	drain := func() {
		for _, u := range users {
			<-u.done
			d.err = errors.Join(d.err, u.err)
		}
		close(d.done)
	}
	if len(users) > 0 && utils.InCallback() {
		go drain()
		return ErrReentrant
	}
	drain()
	return d.err
}

func (d *Dependency) Require(c *Lifecycle) error {
	if !c.Active() || !d.owner.Active() || d.closing.Load() {
		return ErrClosed
	}
	if c == d.owner {
		return nil
	}
	if current := c.uses.Load(); current != nil {
		if _, ok := (*current)[d]; ok {
			return nil
		}
	}
	var g *graph
	for {
		g = c.graph.lock()
		other := d.owner.graph
		for other.next.Load() != nil {
			other = other.next.Load()
		}
		if g == other {
			break
		}
		if !other.TryLock() {
			g.Unlock()
			other.lock().Unlock()
			continue
		}
		if other.next.Load() != nil {
			other.Unlock()
			g.Unlock()
			continue
		}
		if g.rank < other.rank {
			g, other = other, g
		} else if g.rank == other.rank {
			g.rank++
		}
		other.next.Store(g)
		other.Unlock()
		break
	}
	defer g.Unlock()
	if !c.Active() || !d.owner.Active() || d.closing.Load() {
		return ErrClosed
	}
	if d.users[c] {
		return nil
	}
	seen := map[*Lifecycle]bool{}
	stack := []*Lifecycle{d.owner}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if n == c {
			return ErrCycle
		}
		if seen[n] {
			continue
		}
		seen[n] = true
		if n.parent != nil {
			stack = append(stack, n.parent)
		}
		if deps := n.uses.Load(); deps != nil {
			for dep := range *deps {
				stack = append(stack, dep.owner)
			}
		}
	}
	var deps map[*Dependency]struct{}
	if current := c.uses.Load(); current != nil {
		deps = maps.Clone(*current)
	} else {
		deps = make(map[*Dependency]struct{})
	}
	deps[d] = struct{}{}
	d.users[c] = true
	d.owner.children[c] = true
	c.uses.Store(&deps)
	return nil
}
