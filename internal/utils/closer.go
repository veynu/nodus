package utils

type CloseFunc func() error

func (f CloseFunc) Close() error { return f() }
