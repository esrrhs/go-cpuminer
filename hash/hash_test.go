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
	if Supported("rx/0") || Test("rx/0") {
		t.Fatal("rx/0 should stay unsupported until the RandomX phase")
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
	if h.Sum(input, "rx/0", 0, make([]byte, 32)) != nil {
		t.Fatal("unsupported algo should return nil")
	}
}
