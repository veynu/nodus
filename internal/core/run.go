package core

import (
	"context"
	"errors"
	"io"

	"github.com/veynu/nodus/internal/lifecycle"
	"github.com/veynu/nodus/internal/service"
)

func (c *Context) Run(fn func(*Context) error, options ...RunOptions) (io.Closer, error) {
	restart := len(options) > 0 && options[0].Restart
	host := c.Fork()
	start := func() (*Context, *service.Unavailable, error) {
		for {
			child := host.Fork()
			err := child.Do(func() error { return fn(child) })
			if err == nil {
				return child, nil, nil
			}
			child.Stop(context.Canceled)
			<-child.Closed()
			cleanup := child.Close()
			var missing *service.Unavailable
			if restart && cleanup == nil {
				if errors.As(err, &missing) {
					return nil, missing, nil
				}
				if errors.Is(context.Cause(child), lifecycle.ErrDependency) && (errors.Is(err, lifecycle.ErrClosed) || errors.Is(err, context.Canceled)) {
					continue
				}
			}
			return nil, nil, errors.Join(err, cleanup)
		}
	}
	child, missing, err := start()
	if err != nil {
		return nil, errors.Join(err, host.Close())
	}
	err = host.life.Go(func(ctx context.Context) error {
		for {
			if child != nil {
				select {
				case <-ctx.Done():
					return nil
				case <-child.Closed():
				}
				if err := child.Close(); err != nil && host.Active() {
					return err
				}
				if !restart || !errors.Is(context.Cause(child), lifecycle.ErrDependency) {
					host.Stop(context.Cause(child))
					return nil
				}
			} else {
				if missing.Wait(ctx) != nil {
					return nil
				}
			}
			var err error
			child, missing, err = start()
			if err != nil {
				if !host.Active() {
					return nil
				}
				if host.handler != nil {
					err = host.handler(host, err)
				}
				host.Stop(err)
				return err
			}
		}
	})
	if err != nil {
		return nil, errors.Join(err, host.Close())
	}
	return host, nil
}
