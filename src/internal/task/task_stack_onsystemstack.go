//go:build (exec.single || exec.multicore || exec.workers) && !stack.asyncify && !tinygo.riscv

package task

// OnSystemStack returns whether the caller is running on the system stack.
func OnSystemStack() bool {
	// If there is no active goroutine, this must be the system stack.
	return Current() == nil
}
