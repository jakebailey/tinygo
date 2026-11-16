//go:build !((darwin || linux) && exec.workers && (amd64 || arm64))

package pprof

import (
	"errors"
	"io"
)

func StartCPUProfile(w io.Writer) error {
	return errors.New("cpu profiling is not supported on this target")
}

func StopCPUProfile() {
}
