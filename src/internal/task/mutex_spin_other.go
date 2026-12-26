//go:build !tinygo.unicore && (!exec.workers || (!amd64 && !arm64))

package task

func (m *Mutex) spinLock() bool {
	return false
}
