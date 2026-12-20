package hash

import (
	"encoding/hex"
	"testing"
)

func TestCubeHash512(t *testing.T) {
	in := make([]byte, 80)
	for i := range in {
		in[i] = byte(i * 3)
	}
	cases := []struct{ in, want string }{
		{"", ""},
		{string(in), "57485f26304b4b6f0ba0ec2dc185c9cfa72f0f356cff270e922712cb13947477c63b329cf2782c031fe1d063e410814aeb95af58d7b7a4c3e262df826d6df58c"},
		{"abc", ""},
	}
	for _, c := range cases {
		got := hex.EncodeToString(cubehash512Sum([]byte(c.in)))
		if c.want != "" && got != c.want {
			t.Fatalf("cubehash512(%q) = %s, want %s", c.in, got, c.want)
		}
		t.Logf("cubehash512(len=%d) = %s", len(c.in), got)
	}
}
