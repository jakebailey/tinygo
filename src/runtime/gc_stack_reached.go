//go:build stack.asyncify || exec.single || exec.multicore || exec.workers

package runtime

import "internal/task"

// stackReached is called with the start and the header of a goroutine stack.
func stackReached(start, header uintptr) { task.StackReached(start, header) }
