//go:build cuda && cgo && (windows || linux)

package hash

import "testing"

func TestCnOccupancyBlocks(t *testing.T) {
	// GTX 1070 (GP104): 96 KiB shared, 64K registers and 2048 threads per SM.
	if got := cnOccupancyBlocks(98304, 65536, 2048, 32); got != 4 {
		t.Fatalf("GTX 1070 occupancy = %d, want 4", got)
	}
	if got := cnOccupancyBlocks(0, 65536, 2048, 32); got != 1 {
		t.Fatalf("unknown device occupancy = %d, want 1", got)
	}
}

func TestCnBatchForMem(t *testing.T) {
	// GTX 1070: 7211 MiB free, 15 SMs, 4 resident blocks of 64 threads.
	const (
		free    = 7211
		smCount = 15
		occ     = 4
		mem2M   = 2 << 20
		mem1M   = 1 << 20
		mem256K = 256 << 10
		mem4M   = 4 << 20
	)
	cases := []struct {
		name     string
		memBytes int
		want     int
	}{
		{"2 MiB", mem2M, 2880},
		{"1 MiB", mem1M, 3840},
		{"256 KiB", mem256K, 3840},
		{"4 MiB", mem4M, 1536},
	}
	for _, c := range cases {
		if got := cnBatchForMem(free, c.memBytes, smCount, occ); got != c.want {
			t.Fatalf("%s batch = %d, want %d", c.name, got, c.want)
		}
	}
	if got := cnBatchForMem(free, mem2M, 0, 0); got != 3072 {
		t.Fatalf("unknown-SM batch = %d, want 3072", got)
	}
	if got := cnBatchForMem(1024, mem2M, smCount, occ); got != 0 {
		t.Fatalf("no-margin batch = %d, want 0", got)
	}
	if got := cnBatchForMem(free, 0, smCount, occ); got != 0 {
		t.Fatalf("zero-mem batch = %d, want 0", got)
	}
}
