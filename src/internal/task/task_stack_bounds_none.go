//go:build !exec.workers

package task

import (
	"internal/gclayout"
	"unsafe"
)

type stackBounds struct{}

func (b *stackBounds) set(top uintptr) {}

func allocTaskStack(size uintptr) unsafe.Pointer {
	return runtime_alloc(size, gclayout.Conservative.AsPtr())
}

func recycleTaskStack(stack unsafe.Pointer, bounds stackBounds) {}
