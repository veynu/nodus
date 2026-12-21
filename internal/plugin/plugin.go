package plugin

import "github.com/veynu/nodus/internal/core"

type Plugin interface {
	Enable(*core.Context) error
}
