//go:build (esp32 || esp32s3) && exec.multicore

package interrupt

import "device/esp"

func currentCPU() uint32 {
	return esp.CurrentCPU()
}
