//go:build linux && exec.workers && (amd64 || arm64)

package runtime

//export tinygo_cpuprof_stack_bounds
func cpuprofStackBounds(sp uintptr, lo, hi *uintptr) int32 {
	w := currentWorker()
	if w == nil {
		return 0
	}
	if t := w.task; t != nil {
		bot, top := t.StackBounds()
		if sp >= bot && sp <= top {
			*lo = sp
			*hi = top
			return 1
		}
	}
	if sp >= w.stackBottom && sp <= w.stackTop {
		*lo = sp
		*hi = w.stackTop
		return 1
	}
	return 0
}
