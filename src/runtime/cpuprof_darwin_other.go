//go:build darwin && !exec.workers

package runtime

//export tinygo_cpuprof_workers_lock
func cpuprofWorkersLock() {}

//export tinygo_cpuprof_workers_unlock
func cpuprofWorkersUnlock() {}

//export tinygo_cpuprof_worker_stack_bounds
func cpuprofWorkerStackBounds(thread, sp uintptr, lo, hi *uintptr) int32 {
	return 0
}
