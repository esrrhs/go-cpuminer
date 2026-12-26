//go:build cuda && cgo && (windows || linux)

package hash

// The KawPow control sequence (dst/src register selections and random
// selectors) only depends on height/kpPeriodLength, not on the header or
// nonce. It is generated once on the CPU, with every selector already reduced
// to the operation case and rotation the GPU kernel needs, and uploaded to the
// GPU in the layout kawpow_cuda.cu reads:
//
//	cache ops: 64*11 u32 words {src[0:5], dst[5:10], case[10:12], x[12:17]}
//	math ops:  64*18 u32 words {src1[0:5], src2[5:10], dst[10:15], math[15:19],
//	                            merge case[19:21], merge x[21:26]}
//	final ops: 64*4  u32 words {dst[0:5], case[5:7], x[7:12]}
//
// Case and x are selector%4 and (selector>>16)%31+1 for merges, selector%11
// for random math. Precomputing them removes the modulo sequences and
// selector decoding from the inner loop.
const (
	kpProgCacheOffset = 0
	kpProgCacheWords  = kpAccesses * kpCntCache
	kpProgMathOffset  = kpProgCacheOffset + kpProgCacheWords
	kpProgMathWords   = kpAccesses * kpCntMath
	kpProgFinalOffset = kpProgMathOffset + kpProgMathWords
	kpProgFinalWords  = kpAccesses * 4
	kpProgWords       = kpProgFinalOffset + kpProgFinalWords
)

func kpMergeX(sel uint32) uint32 {
	return (sel>>16)%31 + 1
}

// kpBuildProgram builds the GPU control program for height. The sequence of
// KISS99 calls matches the loop in kawpowCalculate exactly.
func kpBuildProgram(height uint32) []uint32 {
	prog := make([]uint32, kpProgWords)
	progNumber := height / kpPeriodLength
	z := kpFnv1a(kpFnvOffset, progNumber)
	w := kpFnv1a(z, 0)
	jsr := kpFnv1a(w, progNumber)
	jcong := kpFnv1a(jsr, 0)

	var dstSeq, srcSeq [kpRegs]uint32
	for i := uint32(0); i < kpRegs; i++ {
		dstSeq[i] = i
		srcSeq[i] = i
	}
	for i := uint32(kpRegs); i > 1; i-- {
		j := kpKiss99(&z, &w, &jsr, &jcong) % i
		dstSeq[i-1], dstSeq[j] = dstSeq[j], dstSeq[i-1]
		j = kpKiss99(&z, &w, &jsr, &jcong) % i
		srcSeq[i-1], srcSeq[j] = srcSeq[j], srcSeq[i-1]
	}
	z0, w0, jsr0, jcong0 := z, w, jsr, jcong

	for r := uint32(0); r < kpAccesses; r++ {
		z, w, jsr, jcong = z0, w0, jsr0, jcong0
		var dstCounter, srcCounter uint32
		for i := uint32(0); i < kpCntMath; i++ {
			if i < kpCntCache {
				src := srcSeq[srcCounter%kpRegs]
				srcCounter++
				dst := dstSeq[dstCounter%kpRegs]
				dstCounter++
				sel := kpKiss99(&z, &w, &jsr, &jcong)
				prog[kpProgCacheOffset+int(r*kpCntCache+i)] =
					src | dst<<5 | (sel%4)<<10 | kpMergeX(sel)<<12
			}
			if i < kpCntMath {
				srcRnd := kpKiss99(&z, &w, &jsr, &jcong) % (kpRegs * (kpRegs - 1))
				src1 := srcRnd % kpRegs
				src2 := srcRnd / kpRegs
				if src2 >= src1 {
					src2++
				}
				sel1 := kpKiss99(&z, &w, &jsr, &jcong)
				dst := dstSeq[dstCounter%kpRegs]
				dstCounter++
				sel2 := kpKiss99(&z, &w, &jsr, &jcong)
				prog[kpProgMathOffset+int(r*kpCntMath+i)] =
					src1 | src2<<5 | dst<<10 | (sel1%11)<<15 | (sel2%4)<<19 | kpMergeX(sel2)<<21
			}
		}
		for i := uint32(0); i < 4; i++ {
			var dst uint32
			if i != 0 {
				dst = dstSeq[dstCounter%kpRegs]
				dstCounter++
			}
			sel := kpKiss99(&z, &w, &jsr, &jcong)
			prog[kpProgFinalOffset+int(r*4+i)] =
				dst | (sel%4)<<5 | kpMergeX(sel)<<7
		}
	}
	return prog
}
