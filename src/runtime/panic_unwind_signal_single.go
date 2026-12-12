//go:build (tinygo.unwind.explicit || tinygo.unwind.asyncify) && !exec.multicore && !scheduler.threads

package runtime

// The signal is only set while returning synchronously to the defer frame
// recorded in PanicState, and is cleared before deferred calls can schedule.
var unwindPendingSignal bool

func getUnwindSignal() bool {
	return unwindPendingSignal
}

//go:noheap
func setUnwindSignal(unwinding bool) {
	unwindPendingSignal = unwinding
}
