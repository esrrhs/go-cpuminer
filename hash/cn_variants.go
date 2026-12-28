package hash

import (
	"encoding/binary"

	"github.com/esrrhs/gohome/crypto/cryptonight/inter/blake256"
)

// Flags shared with the generic CryptoNight CUDA kernel in cn_cuda.cu. The
// generic kernel covers every CryptoNight variant in this package that is not
// cn/gpu or cn/ccx.
const (
	cnFlagV1      uint32 = 1 << iota // CryptoNight variant 1 tweaks
	cnFlagV2                         // CryptoNight variant 2 shuffle and integer math
	cnFlagReverse                    // reversed variant 2 shuffle (cn/rwz, cn/upx2)
	cnFlagHeavy                      // CryptoNight heavy init, main loop and implode
	cnFlagXHV                        // heavy/xhv division tweak
	cnFlagRTO                        // rto/tube scratchpad tweak after byteAdd
	cnFlagRand                       // cn/r random math
	cnFlagHeavySR                    // heavy single round (cn-heavy/tube)
)

// cnParams describes one CryptoNight variant for the generic CUDA kernel. The
// values mirror gohome's crypto/cryptonight and cnExtVariants in cn_ext.go.
type cnParams struct {
	memBytes   int
	iterations int
	maskBytes  int // address AND mask in bytes
	variant1   bool
	variant2   bool
	reverse    bool
	heavy      bool
	xhv        bool
	rto        bool
	randMath   bool
	heavySR    bool
}

func (p cnParams) flags() uint32 {
	var f uint32
	if p.variant1 {
		f |= cnFlagV1
	}
	if p.variant2 {
		f |= cnFlagV2
	}
	if p.reverse {
		f |= cnFlagReverse
	}
	if p.heavy {
		f |= cnFlagHeavy
	}
	if p.xhv {
		f |= cnFlagXHV
	}
	if p.rto {
		f |= cnFlagRTO
	}
	if p.randMath {
		f |= cnFlagRand
	}
	if p.heavySR {
		f |= cnFlagHeavySR
	}
	return f
}

// cnClassicParams lists the CryptoNight algorithms from gohome's
// crypto/cryptonight package. Parameters follow its sum0/sum1/sum2/sumr and
// the heavy, lite, pico, rwz, zls, rto, xao, double and half variants.
var cnClassicParams = map[string]cnParams{
	"cn/0":        {memBytes: 2 << 20, iterations: 524288, maskBytes: 2<<20 - 16},
	"cn/1":        {memBytes: 2 << 20, iterations: 524288, maskBytes: 2<<20 - 16, variant1: true},
	"cn/2":        {memBytes: 2 << 20, iterations: 524288, maskBytes: 2<<20 - 16, variant2: true},
	"cn/r":        {memBytes: 2 << 20, iterations: 524288, maskBytes: 2<<20 - 16, variant2: true, randMath: true},
	"cn/fast":     {memBytes: 2 << 20, iterations: 262144, maskBytes: 2<<20 - 16, variant1: true},
	"cn/half":     {memBytes: 2 << 20, iterations: 262144, maskBytes: 2<<20 - 16, variant2: true},
	"cn/xao":      {memBytes: 2 << 20, iterations: 1048576, maskBytes: 2<<20 - 16},
	"cn/rto":      {memBytes: 2 << 20, iterations: 524288, maskBytes: 2<<20 - 16, variant1: true, rto: true},
	"cn/rwz":      {memBytes: 2 << 20, iterations: 393216, maskBytes: 2<<20 - 16, variant2: true, reverse: true},
	"cn/zls":      {memBytes: 2 << 20, iterations: 393216, maskBytes: 2<<20 - 16, variant2: true},
	"cn/double":   {memBytes: 2 << 20, iterations: 1048576, maskBytes: 2<<20 - 16, variant2: true},
	"cn-lite/0":   {memBytes: 1 << 20, iterations: 262144, maskBytes: 1<<20 - 16},
	"cn-lite/1":   {memBytes: 1 << 20, iterations: 262144, maskBytes: 1<<20 - 16, variant1: true},
	"cn-heavy/0":  {memBytes: 4 << 20, iterations: 262144, maskBytes: 4<<20 - 16, heavy: true},
	"cn-heavy/tube": {memBytes: 4 << 20, iterations: 262144, maskBytes: 4<<20 - 16, heavy: true, variant1: true, rto: true, heavySR: true},
	"cn-heavy/xhv":  {memBytes: 4 << 20, iterations: 262144, maskBytes: 4<<20 - 16, heavy: true, xhv: true},
	"cn-pico":       {memBytes: 256 << 10, iterations: 65536, maskBytes: 0x1FFF0, variant2: true},
	"cn-pico/tlo":   {memBytes: 256 << 10, iterations: 65536, maskBytes: 0x3FFF0, variant2: true},
}

// cnGenericParams returns the generic CUDA kernel parameters for algo. cn/gpu
// and cn/ccx have dedicated kernels and return false.
func cnGenericParams(algo string) (cnParams, bool) {
	if p, ok := cnClassicParams[algo]; ok {
		return p, true
	}
	v, ok := cnExtVariants[algo]
	if !ok || v.conceal {
		return cnParams{}, false
	}
	p := cnParams{
		memBytes:   v.memBytes,
		iterations: v.iterations,
		maskBytes:  v.memBytes - 16,
	}
	if v.maskBytes != 0 {
		p.maskBytes = v.maskBytes - 16
	}
	switch v.base {
	case 1:
		p.variant1 = true
	case 2:
		p.variant2 = true
	}
	p.reverse = v.reverse
	return p, true
}

// cnGPUParamsFor returns the scratchpad parameters used to pick a batch size
// for every CryptoNight algorithm the CUDA backend accelerates.
func cnGPUParamsFor(algo string) (cnParams, bool) {
	if algo == cnGPUAlgo || algo == cnCCXAlgo {
		return cnParams{memBytes: 2 << 20}, true
	}
	return cnGenericParams(algo)
}

// cnV4RandomMathInit is gohome's v4_random_math_init, which generates the
// height dependent cn/r instruction program. The result is packed as 71 pairs
// of words: word0 = opcode | dst<<8 | src<<16, word1 = ADD constant.
func cnV4RandomMathInit(height uint64) []uint32 {
	const (
		totalLatency = 15 * 3
		numMin       = 60
		numMax       = 70
		aluCountMul  = 1
		aluCount     = 3
	)
	const (
		opMul uint8 = iota
		opAdd
		opSub
		opRor
		opRol
		opXor
		opRet
		opCount
	)
	opLatency := [opCount]int{3, 2, 1, 2, 2, 1}
	asicOpLatency := [opCount]int{3, 1, 1, 1, 1, 1}
	opALUs := [opCount]int{aluCountMul, aluCount, aluCount, aluCount, aluCount, aluCount}

	var data [32]byte
	binary.LittleEndian.PutUint64(data[:8], height)
	data[20] = 0xDA // -38, change seed
	dataIndex := len(data)

	type v4Inst struct {
		opcode uint8
		dst    uint8
		src    uint8
		c      uint32
	}
	code := make([]v4Inst, numMax+1)
	var codeSize int
	var r8Used bool

	checkData := func(need int) {
		if dataIndex+need > len(data) {
			data = blake256.Sum256(data[:])
			dataIndex = 0
		}
	}

	for {
		var latency [9]int
		var asicLatency [9]int
		instData := [9]uint32{0, 1, 2, 3, 0xFFFFFF, 0xFFFFFF, 0xFFFFFF, 0xFFFFFF, 0xFFFFFF}
		var aluBusy [totalLatency + 1][aluCount]bool
		var isRotation [opCount]bool
		var rotated [4]bool
		rotateCount := 0
		isRotation[opRor] = true
		isRotation[opRol] = true
		numRetries := 0
		codeSize = 0
		totalIterations := 0
		r8Used = false

		for (latency[0] < totalLatency || latency[1] < totalLatency || latency[2] < totalLatency || latency[3] < totalLatency) && numRetries < 64 {
			totalIterations++
			if totalIterations > 256 {
				break
			}
			checkData(1)
			c := data[dataIndex]
			dataIndex++

			opcode := c & ((1 << 3) - 1)
			if opcode == 5 {
				checkData(1)
				if int8(data[dataIndex]) >= 0 {
					opcode = opRor
				} else {
					opcode = opRol
				}
				dataIndex++
			} else if opcode >= 6 {
				opcode = opXor
			} else if opcode <= 2 {
				opcode = opMul
			} else {
				opcode = opcode - 2
			}

			dstIndex := (c >> 3) & ((1 << 2) - 1)
			srcIndex := (c >> 5) & ((1 << 3) - 1)
			a := int(dstIndex)
			b := int(srcIndex)

			if (opcode == opAdd || opcode == opSub || opcode == opXor) && a == b {
				b = 8
				srcIndex = 8
			}
			if isRotation[opcode] && rotated[a] {
				continue
			}
			left := instData[a] & 0xFFFF00
			right1 := uint32(opcode) << 8
			right2 := (instData[b] & 255) << 16
			if opcode != opMul && left == right1+right2 {
				continue
			}

			nextLatency := latency[b]
			if latency[a] > nextLatency {
				nextLatency = latency[a]
			}
			aluIndex := -1
			for nextLatency < totalLatency {
				for i := opALUs[opcode] - 1; i >= 0; i-- {
					if !aluBusy[nextLatency][i] {
						if opcode == opAdd && aluBusy[nextLatency+1][i] {
							continue
						}
						if isRotation[opcode] && nextLatency < rotateCount*opLatency[opcode] {
							continue
						}
						aluIndex = i
						break
					}
				}
				if aluIndex >= 0 {
					break
				}
				nextLatency++
			}
			if nextLatency > latency[a]+7 {
				continue
			}
			nextLatency += opLatency[opcode]
			if nextLatency <= totalLatency {
				if isRotation[opcode] {
					rotateCount++
				}
				aluBusy[nextLatency-opLatency[opcode]][aluIndex] = true
				latency[a] = nextLatency
				if asicLatency[a] > asicLatency[b] {
					asicLatency[a] += asicOpLatency[opcode]
				} else {
					asicLatency[a] = asicLatency[b] + asicOpLatency[opcode]
				}
				rotated[a] = isRotation[opcode]
				instData[a] = uint32(codeSize) + (uint32(opcode) << 8) + ((instData[b] & 255) << 16)
				code[codeSize] = v4Inst{opcode: opcode, dst: dstIndex, src: srcIndex}
				if srcIndex == 8 {
					r8Used = true
				}
				if opcode == opAdd {
					aluBusy[nextLatency-opLatency[opcode]+1][aluIndex] = true
					checkData(4)
					code[codeSize].c = binary.LittleEndian.Uint32(data[dataIndex:])
					dataIndex += 4
				}
				codeSize++
				if codeSize >= numMin {
					break
				}
			} else {
				numRetries++
			}
		}

		prevCodeSize := codeSize
		for codeSize < numMax && asicLatency[0] < totalLatency && asicLatency[1] < totalLatency &&
			asicLatency[2] < totalLatency && asicLatency[3] < totalLatency {
			minIdx, maxIdx := 0, 0
			for i := 1; i < 4; i++ {
				if asicLatency[i] < asicLatency[minIdx] {
					minIdx = i
				}
				if asicLatency[i] > asicLatency[maxIdx] {
					maxIdx = i
				}
			}
			pattern := [3]uint8{opRor, opMul, opMul}
			opcode := pattern[(codeSize-prevCodeSize)%3]
			latency[minIdx] = latency[maxIdx] + opLatency[opcode]
			asicLatency[minIdx] = asicLatency[maxIdx] + asicOpLatency[opcode]
			code[codeSize] = v4Inst{opcode: opcode, dst: uint8(minIdx), src: uint8(maxIdx)}
			codeSize++
		}

		if !(!r8Used || codeSize < numMin || codeSize > numMax) {
			break
		}
	}

	code[codeSize] = v4Inst{opcode: opRet}
	out := make([]uint32, 2*(numMax+1))
	for i := range code {
		out[2*i] = uint32(code[i].opcode) | uint32(code[i].dst)<<8 | uint32(code[i].src)<<16
		out[2*i+1] = code[i].c
	}
	return out
}
