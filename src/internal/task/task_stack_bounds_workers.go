//go:build exec.workers

package task

import "unsafe"

type stackBounds struct {
	top uintptr
}

func (b *stackBounds) set(top uintptr) {
	b.top = top
}

// StackBounds returns the lowest and highest addresses of this task's stack.
func (t *Task) StackBounds() (bottom, top uintptr) {
	return uintptr(unsafe.Pointer(t.state.canaryPtr)), t.state.stackBounds.top
}

// StackTop returns the top of the current task's stack, or 0 if no task is active.
func StackTop() uintptr {
	if t := Current(); t != nil {
		return t.state.stackBounds.top
	}
	return 0
}
