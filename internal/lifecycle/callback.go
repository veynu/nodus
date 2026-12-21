package lifecycle

import (
	"runtime"
	"strings"
)

func InCallback() bool {
	var pcs [32]uintptr
	for skip := 2; ; {
		n := runtime.Callers(skip, pcs[:])
		if n == 0 {
			return false
		}

		frames := runtime.CallersFrames(pcs[:n])
		for {
			f, more := frames.Next()
			if strings.HasSuffix(f.Function, "/internal/lifecycle.(*Lifecycle).Do") ||
				strings.HasSuffix(f.Function, "/internal/lifecycle.(*Lifecycle).Go.func1") ||
				strings.HasSuffix(f.Function, "/internal/lifecycle.(*Registration).Close") {
				return true
			}

			if !more {
				break
			}
		}

		if n < len(pcs) {
			return false
		}

		skip += n
	}
}
