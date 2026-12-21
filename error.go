package nodus

import (
	"context"
	"errors"
	"io"

	"github.com/veynu/nodus/internal/lifecycle"
)

type ErrorHandler func(*Context, error) error

func (c *Context) WithErrorHandler(h ErrorHandler) *Context {
	v := *c
	v.handler = func(ctx *Context, err error) error {
		if h != nil {
			err = h(ctx, err)
		}

		if err != nil && c.handler != nil {
			return c.handler(ctx, err)
		}

		return err
	}

	return &v
}

func (c *Context) Register(resource io.Closer) (io.Closer, error) {
	if c.handler == nil || resource == nil {
		return c.life.Register(resource)
	}

	return c.life.Register(lifecycle.CloseFunc(func() error {
		if err := resource.Close(); err != nil {
			return c.handler(c, err)
		}

		return nil
	}))
}

func (c *Context) Initialize(init func() (io.Closer, error)) (io.Closer, error) {
	if c.handler == nil {
		return c.life.Initialize(init)
	}

	return c.life.Initialize(func() (io.Closer, error) {
		resource, err := init()
		if resource == nil {
			return nil, err
		}

		return lifecycle.CloseFunc(func() error {
			if cleanup := resource.Close(); cleanup != nil {
				return c.handler(c, cleanup)
			}

			return nil
		}), err
	})
}

func (c *Context) Go(fn func(context.Context) error) error {
	return c.life.Go(func(_ context.Context) error {
		err := fn(c)
		if err != nil && !errors.Is(err, c.Err()) && c.handler != nil {
			return c.handler(c, err)
		}

		return err
	})
}
