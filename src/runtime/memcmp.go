package runtime

import "unsafe"

func memCompareNop(x, y unsafe.Pointer, size uintptr) bool {
	return true
}

//go:nobounds
func memCompareBytes(x, y unsafe.Pointer, n uintptr) bool {
	if x == y {
		return true
	}
	// Compare word-sized chunks when both pointers are aligned.
	const wordSize = unsafe.Sizeof(uintptr(0))
	if uintptr(x)%wordSize == 0 && uintptr(y)%wordSize == 0 {
		for n >= wordSize {
			if *(*uintptr)(x) != *(*uintptr)(y) {
				return false
			}
			x = unsafe.Add(x, wordSize)
			y = unsafe.Add(y, wordSize)
			n -= wordSize
		}
	}
	// Compare remaining bytes (or all bytes if unaligned).
	for n > 0 {
		if *(*uint8)(x) != *(*uint8)(y) {
			return false
		}
		x = unsafe.Add(x, 1)
		y = unsafe.Add(y, 1)
		n--
	}
	return true
}

//go:nobounds
func memCompareFloat32(x, y *float32, size uintptr) bool {
	return *x == *y
}

//go:nobounds
func memCompareFloat64(x, y *float64, size uintptr) bool {
	return *x == *y
}

//go:nobounds
func memCompareString(x, y *string, size uintptr) bool {
	return *x == *y
}

//go:nobounds
func memCompareInterface(x, y *interface{}, size uintptr) bool {
	return *x == *y
}
