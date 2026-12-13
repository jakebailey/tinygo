//go:build exec.workers

package task

import (
	"internal/gclayout"
	"unsafe"
)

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

const maxFreeTaskStacks = 16

type freeTaskStack struct {
	next *freeTaskStack
	size uintptr
}

var (
	freeTaskStacks     *freeTaskStack
	freeTaskStackCount int
)

func allocTaskStack(size uintptr) unsafe.Pointer {
	lockScheduler()
	for p := &freeTaskStacks; *p != nil; p = &(*p).next {
		if s := *p; s.size == size {
			*p = s.next
			freeTaskStackCount--
			unlockScheduler()
			*s = freeTaskStack{}
			return unsafe.Pointer(s)
		}
	}
	unlockScheduler()
	return runtime_alloc(size, gclayout.Conservative.AsPtr())
}

// recycleTaskStack clears an exited goroutine's stack outside schedulerLock
// and keeps it in a small bounded pool for reuse. Call with schedulerLock held,
// it is held again on return.
func recycleTaskStack(stack unsafe.Pointer, bounds stackBounds) {
	if stack == nil || bounds.top <= uintptr(stack) || freeTaskStackCount >= maxFreeTaskStacks {
		return
	}
	size := bounds.top - uintptr(stack)
	if size < unsafe.Sizeof(freeTaskStack{}) {
		return
	}
	unlockScheduler()
	clear(unsafe.Slice((*byte)(stack), size))
	lockScheduler()
	if freeTaskStackCount >= maxFreeTaskStacks {
		return
	}
	s := (*freeTaskStack)(stack)
	*s = freeTaskStack{next: freeTaskStacks, size: size}
	freeTaskStacks = s
	freeTaskStackCount++
}
