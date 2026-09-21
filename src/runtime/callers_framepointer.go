//go:build (darwin || (linux && !baremetal && !nintendoswitch)) && (386 || amd64 || arm64) && !scheduler.asyncify

package runtime

import (
	"internal/task"
	"unsafe"
)

//export llvm.frameaddress.p0
func frameAddress(level uint32) unsafe.Pointer

//go:noinline
func Callers(skip int, pc []uintptr) int {
	if len(pc) == 0 {
		return 0
	}

	n := 0
	if skip <= 0 {
		fn := Callers
		// Use a synthetic return PC that adjusts back to the function entry.
		pc[n] = (*[2]uintptr)(unsafe.Pointer(&fn))[1] + 1
		n++
		if n == len(pc) {
			return n
		}
	} else {
		skip--
	}

	top := task.StackTop()
	if top == 0 {
		top = stackTop
	}
	frame := uintptr(frameAddress(0))
	for frame != 0 && frame+2*unsafe.Sizeof(frame) <= top {
		words := (*[2]uintptr)(unsafe.Pointer(frame))
		next := words[0]
		returnPC := words[1]
		callPC := returnPC
		if callPC != 0 {
			callPC--
		}
		if !isCallWrapperPC(callPC) {
			if skip == 0 {
				pc[n] = returnPC
				n++
				if n == len(pc) {
					return n
				}
			} else {
				skip--
			}
		}
		if next <= frame || next > top || next%unsafe.Alignof(frame) != 0 {
			break
		}
		frame = next
	}
	return n
}
