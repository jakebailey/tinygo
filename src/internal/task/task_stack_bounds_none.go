//go:build (exec.single || exec.multicore) && !stack.asyncify

package task

import "unsafe"

type stackBounds struct{}

func (b *stackBounds) set(top uintptr) {}

func allocTaskStack(size uintptr) unsafe.Pointer {
	return runtime_alloc(size, stackLayout())
}

func recycleTaskStack(stack unsafe.Pointer, bounds stackBounds) {}
