package hash

import "testing"

func TestSupportedMatchesAlgo(t *testing.T) {
	names := Algo()
	if len(names) == 0 {
		t.Fatal("no algorithms")
	}
	for _, name := range names {
		if !Supported(name) {
			t.Errorf("%s listed but not supported", name)
		}
		if !Test(name) {
			t.Errorf("vector check failed for %s", name)
		}
	}
	if !Supported("rx/0") || !Test("rx/0") {
		t.Fatal("rx/0 should be supported by the RandomX implementation")
	}
	if !Supported("rx/wow") || !Test("rx/wow") {
		t.Fatal("rx/wow should be supported by the RandomX implementation")
	}
	if !Supported("rx/arq") || !Test("rx/arq") {
		t.Fatal("rx/arq should be supported by the RandomX implementation")
	}
	if !Supported("rx/sfx") || !Test("rx/sfx") {
		t.Fatal("rx/sfx should be supported by the RandomX implementation")
	}
	if !Supported("rx/keva") || !Test("rx/keva") {
		t.Fatal("rx/keva should be supported by the RandomX implementation")
	}
	if !Supported("argon2/chukwa") || !Test("argon2/chukwa") {
		t.Fatal("argon2/chukwa should be supported")
	}
	if !Supported("astrobwt") || !Test("astrobwt") {
		t.Fatal("astrobwt should be supported")
	}
}

func TestSumCryptoNight(t *testing.T) {
	h := New()
	input := make([]byte, 76)
	for i := range input {
		input[i] = byte(i)
	}
	out := h.Sum(input, "cn/0", 0, nil)
	if len(out) != 32 {
		t.Fatalf("hash len = %d", len(out))
	}
	if got := h.Sum(input, "rx/arq", 0, TestKey); len(got) != 32 {
		t.Fatalf("rx/arq hash len = %d", len(got))
	}
	if h.Sum(input, "rx/0", 0, nil) != nil {
		t.Fatal("randomx without seed should return nil")
	}
}
