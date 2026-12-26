//go:build !(cortexm33 && (exec.single || exec.multicore))

package task

// HasStackLimit reports whether the hardware checks the goroutine stack limit.
const HasStackLimit = false

func setStackLimit(limit uintptr) {}
