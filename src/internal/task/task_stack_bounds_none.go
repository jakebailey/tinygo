//go:build !exec.workers

package task

type stackBounds struct{}

func (b *stackBounds) set(top uintptr) {}
