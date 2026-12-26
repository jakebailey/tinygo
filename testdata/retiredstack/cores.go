//go:build exec.multicore || exec.workers

package main

import "unsafe"

//go:linkname currentTask runtime.currentTask
func currentTask() unsafe.Pointer
