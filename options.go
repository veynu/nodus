package nodus

import "context"

type Options struct {
	Context      context.Context
	ErrorHandler ErrorHandler
}

type RunOptions struct{ Restart bool }
