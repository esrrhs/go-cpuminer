//go:build !amd64

package yespoweravx

func Pwxform05(x, s0, s1 []uint32, smask uint32) bool {
	return false
}
