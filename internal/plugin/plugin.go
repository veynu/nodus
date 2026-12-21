package plugin

import "nodus/internal/core"

type Plugin interface {
	Enable(*core.Context) error
}
