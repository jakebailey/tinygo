//go:build exec.workers && (amd64 || arm64)

package task

import (
	"device"
	_ "unsafe"
)

const mutexSpinCount = 50

//go:linkname numCPU runtime.NumCPU
func numCPU() int

func (m *Mutex) spinLock() bool {
	if numCPU() <= 1 {
		return false
	}
	for i := 0; i < mutexSpinCount; i++ {
		device.Asm(mutexSpinHint)
		if m.futex.Load() == 0 && m.futex.CompareAndSwap(0, 1) {
			return true
		}
	}
	return false
}
