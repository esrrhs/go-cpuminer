package hash

import (
	"encoding/hex"
	"testing"
)

func TestJH512Vector(t *testing.T) {
	in := make([]byte, 80)
	for i := range in {
		in[i] = byte(i * 3)
	}
	got := hex.EncodeToString(jh512Sum(in))
	want := "e05952cc7281ee18c60e6cd8983d8b3a414048e35dbbe82f9462db37c45f77eddeab4e42fc0bd95b7a4d09253f0df8e2094cef47b9938b35e621ba46fa22514a"
	if got != want {
		t.Fatalf("jh512 = %s, want %s", got, want)
	}
}

func TestJH512Short(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", "90ecf2f76f9d2c8017d979ad5ab96b87d58fc8fc4b83060f3f900774faa2c8fabe69c5f4ff1ec2b61d6b316941cedee117fb04b1f4c5bc1b919ae841c50eec4f"},
		{"abc", "a05eab9c641cb901107d9880bcdf0eedb19b0073188896365921bd200225d9176cf136e7af90d67bdb05dfa3037e48b757d23a905b2270db67255b9eca982973"},
		{"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", "6cf86cb917da42ab5cd01981c1d948fd969418e2dc2381fdf52ce733bac19de01b744586c454b5e4320e44125ffa91f6a9b7b90104b29841c08185185cba6707"},
	}
	for _, c := range cases {
		if got := hex.EncodeToString(jh512Sum([]byte(c.in))); got != c.want {
			t.Fatalf("jh512(%q) = %s, want %s", c.in, got, c.want)
		}
	}
}
