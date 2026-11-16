//go:build !(stack.asyncify || exec.single || exec.multicore || exec.workers)

package runtime

func stackReached(start, header uintptr) {}
