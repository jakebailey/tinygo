//go:build darwin && exec.workers

package runtime

//export tinygo_cpuprof_workers_lock
func cpuprofWorkersLock() {
	workersLock.Lock()
}

//export tinygo_cpuprof_workers_unlock
func cpuprofWorkersUnlock() {
	workersLock.Unlock()
}

//export tinygo_cpuprof_worker_stack_bounds
func cpuprofWorkerStackBounds(thread, sp uintptr, lo, hi *uintptr) int32 {
	for w := allWorkers; w != nil; w = w.next {
		if w.thread == thread {
			if t := w.task; t != nil {
				bot, top := t.StackBounds()
				if sp >= bot && sp <= top {
					*lo = sp
					*hi = top
					return 1
				}
			}
			return 0
		}
	}
	return 0
}
