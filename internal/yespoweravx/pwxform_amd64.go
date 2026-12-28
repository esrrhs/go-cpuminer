//go:build amd64

// Package yespoweravx holds the optional amd64 AVX2 yescrypt pwxform kernel.
// It is a separate package so the hash package can still use cgo under the
// cuda build tag (Go rejects assembly files in cgo packages).
package yespoweravx

func hasAVX2() bool

//go:noescape
func pwxformAVX2(x *uint32, s0 *uint32, s1 *uint32, smask uint32)

var avx2OK = hasAVX2()

// Pwxform05 runs the six yescrypt 0.5 pwxform rounds on x[16] with AVX2 and
// reports whether it handled the call. It returns false on non-AVX2 CPUs or
// unexpected slice sizes so the caller can use the scalar fallback.
func Pwxform05(x, s0, s1 []uint32, smask uint32) bool {
	if !avx2OK || len(x) < 16 || len(s0) < 1024 || len(s1) < 1024 {
		return false
	}
	pwxformAVX2(&x[0], &s0[0], &s1[0], smask)
	return true
}
