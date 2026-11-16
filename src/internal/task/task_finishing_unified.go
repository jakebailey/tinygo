//go:build (exec.single || exec.multicore || exec.workers) && !stack.asyncify

package task

// MarkFinishing does nothing because goroutine stacks are not asyncify heap stacks.
func MarkFinishing() {}
