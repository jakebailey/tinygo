//go:build tinygo.unwind.explicit && exec.multicore

package runtime

var unwindPendingSignal [maxCPU]bool

func getUnwindSignal() bool {
	return unwindPendingSignal[currentCPU()]
}

//go:noheap
func setUnwindSignal(unwinding bool) {
	unwindPendingSignal[currentCPU()] = unwinding
}
