package main

import (
	"math"
	"testing"
)

func TestBitcoinTargetFromDifficulty(t *testing.T) {
	cases := []struct {
		diff float64
		want uint64
	}{
		{1, 4294901760},
		{2, 2147450880},
		{0.01, 429490176000},
		{0.5, 8589803520},
		{1e30, 1},
		{0, math.MaxUint64},
	}
	for _, c := range cases {
		if got := btcTarget(c.diff); got != c.want {
			t.Fatalf("btcTarget(%v) = %d, want %d", c.diff, got, c.want)
		}
	}
}
