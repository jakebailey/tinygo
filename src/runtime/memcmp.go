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

	// Compare word-sized chunks when the pointers can be advanced to the same
	// alignment. This keeps strict-alignment targets safe while still handling
	// common unaligned slices into the same allocation efficiently.
	const wordSize = unsafe.Sizeof(uintptr(0))
	if uintptr(x)&(wordSize-1) == uintptr(y)&(wordSize-1) {
		for n > 0 && uintptr(x)&(wordSize-1) != 0 {
			if *(*uint8)(x) != *(*uint8)(y) {
				return false
			}
			x = unsafe.Add(x, 1)
			y = unsafe.Add(y, 1)
			n--
		}
		for n >= wordSize {
			if *(*uintptr)(x) != *(*uintptr)(y) {
				return false
			}
			x = unsafe.Add(x, wordSize)
			y = unsafe.Add(y, wordSize)
			n -= wordSize
		}
	}

	if n >= 4 && uintptr(x)&3 == 0 && uintptr(y)&3 == 0 {
		for n >= 4 {
			if *(*uint32)(x) != *(*uint32)(y) {
				return false
			}
			x = unsafe.Add(x, 4)
			y = unsafe.Add(y, 4)
			n -= 4
		}
	}
	if n >= 2 && uintptr(x)&1 == 0 && uintptr(y)&1 == 0 {
		for n >= 2 {
			if *(*uint16)(x) != *(*uint16)(y) {
				return false
			}
			x = unsafe.Add(x, 2)
			y = unsafe.Add(y, 2)
			n -= 2
		}
	}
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
