//go:build (esp32 || esp32s3) && !exec.multicore

package runtime

import "runtime/interrupt"

func espEnterFlashSafeSection() (interrupt.State, bool) {
	return interrupt.Disable(), false
}

func espExitFlashSafeSection(state interrupt.State, _ bool) {
	interrupt.Restore(state)
}
