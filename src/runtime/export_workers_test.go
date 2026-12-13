//go:build scheduler.unified && exec.workers

package runtime

// WorkerCountForTest returns the current number of live OS worker threads.
func WorkerCountForTest() int {
	workersLock.Lock()
	n := 0
	for w := allWorkers; w != nil; w = w.next {
		n++
	}
	workersLock.Unlock()
	return n
}

// SetIdleWorkerTimeoutForTest overrides idleWorkerTimeoutNs and returns the previous value.
func SetIdleWorkerTimeoutForTest(ns int64) int64 {
	schedulerLock.Lock()
	prev := idleWorkerTimeoutNs
	idleWorkerTimeoutNs = ns
	schedulerLock.Unlock()
	return prev
}
