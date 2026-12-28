//go:build cuda && cgo && (windows || linux)

package hash

import "testing"

func TestRxOccupancyBlocks(t *testing.T) {
	// GTX 1070 (GP104): 96 KiB shared, 64K registers and 2048 threads per SM.
	if got := rxOccupancyBlocks(98304, 65536, 2048, 32); got != 11 {
		t.Fatalf("GTX 1070 occupancy = %d, want 11", got)
	}
	// Register-limited case: 32K registers fit 8 blocks of 32 threads.
	if got := rxOccupancyBlocks(98304, 32768, 2048, 32); got != 8 {
		t.Fatalf("register-limited occupancy = %d, want 8", got)
	}
	// Thread-limited case: 256 threads per SM fit 8 blocks of 32 threads.
	if got := rxOccupancyBlocks(98304, 65536, 256, 32); got != 8 {
		t.Fatalf("thread-limited occupancy = %d, want 8", got)
	}
	if got := rxOccupancyBlocks(0, 65536, 2048, 32); got != 1 {
		t.Fatalf("unknown device occupancy = %d, want 1", got)
	}
}

func TestRxBatchForMem(t *testing.T) {
	const (
		l3Arq = 262144
		l3WOW = 1048576
		l3V1  = 2097152
		regs  = 256
		extra = 2176
	)
	stride := func(l3 uint64) uint64 { return l3 + regs*16 + extra }
	// GTX 1070: 7211 MiB free, 5280 resident threads.
	const free = 7211
	const resident = 11 * 15 * 32
	cases := []struct {
		name string
		l3   uint64
		want int
	}{
		{"rx/arq", l3Arq, 5280},
		{"rx/wow", l3WOW, 4608},
		{"rx/0", l3V1, 2304},
	}
	for _, c := range cases {
		if got := rxBatchForMem(free, stride(c.l3), resident); got != c.want {
			t.Fatalf("%s batch = %d, want %d", c.name, got, c.want)
		}
	}
	// Without the resident cap rx/arq would pick the memory-limited 8192 cap.
	if got := rxBatchForMem(free, stride(l3Arq), 0); got != 8192 {
		t.Fatalf("rx/arq uncapped batch = %d, want 8192", got)
	}
	if got := rxBatchForMem(rxDatasetMiB+480, stride(l3V1), resident); got != 0 {
		t.Fatalf("exact-margin batch = %d, want 0", got)
	}
	if got := rxBatchForMem(5200, stride(l3V1), resident); got != 1312 {
		t.Fatalf("rx/0 5200 MiB batch = %d, want 1312", got)
	}
	if got := rxBatchForMem(free, 0, resident); got != 0 {
		t.Fatalf("zero-stride batch = %d, want 0", got)
	}
}
