//go:build (!avr && !runtime_memhash_fnv) || (avr && runtime_memhash_wyhash)

package runtime

import (
	"internal/byteorder"
	"math/bits"
	"unsafe"
)

// wyhash v4 (https://github.com/wangyi-fudan/wyhash)
const (
	wy0 = 0xa0761d6478bd642f
	wy1 = 0xe7037ed1a0b428db
)

func wymix(a, b uint64) uint64 {
	if unsafe.Sizeof(uintptr(0)) == 8 {
		hi, lo := bits.Mul64(a, b)
		return hi ^ lo
	}
	ha, hb := a>>32, b>>32
	la, lb := uint64(uint32(a)), uint64(uint32(b))
	return bits.RotateLeft64(ha*lb, 32) ^ (ha * hb) ^ bits.RotateLeft64(hb*la, 32) ^ (la * lb)
}

func hashBytes(p []byte, seed uint64) uint64 {
	seed ^= wymix(seed^wy0, wy1)
	var a, b uint64
	n := len(p)
	if n <= 16 {
		if n >= 4 {
			a = (uint64(byteorder.LEUint32(p)) << 32) | uint64(byteorder.LEUint32(p[(n>>3)<<2:]))
			b = (uint64(byteorder.LEUint32(p[n-4:])) << 32) | uint64(byteorder.LEUint32(p[n-4-((n>>3)<<2):]))
		} else if n > 0 {
			a = (uint64(p[0]) << 16) | (uint64(p[n>>1]) << 8) | uint64(p[n-1])
		}
	} else {
		q := p
		for len(q) > 16 {
			seed = wymix(byteorder.LEUint64(q)^wy1, byteorder.LEUint64(q[8:])^seed)
			q = q[16:]
		}
		a = byteorder.LEUint64(p[n-16:])
		b = byteorder.LEUint64(p[n-8:])
	}
	return wymix(wy1^uint64(n), wymix(a^wy1, b^seed))
}

func hash64(ptr unsafe.Pointer, n, seed uintptr) uint64 {
	return hashBytes(unsafe.Slice((*byte)(ptr), n), uint64(seed))
}

func hash32(ptr unsafe.Pointer, n, seed uintptr) uint32 {
	return uint32(hashBytes(unsafe.Slice((*byte)(ptr), n), uint64(seed)))
}
