//go:build exec.wasip3

package runtime

import "internal/task"

func gcMarkReachable() {
	keepStackObjects()
	task.GCStopWorldAndScan()
}

// Scan globals inside the stop-the-world phase. Called from the STW
// implementation in the internal/task package.
//
//go:linkname gcScanGlobals internal/task.gcScanGlobals
func gcScanGlobals() {
	markGlobals()
}

func gcResumeWorld() {
	task.GCResumeWorld()
}
