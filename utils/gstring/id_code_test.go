package gstring

import (
	"math"
	"testing"
)

func TestIDCode(t *testing.T) {
	id := 1000009

	for i := 0; i <= 100; i += 10 {
		id += i
		code := GenCodeBase34(uint64(id))

		value, err := CodeToIDBase34(code)
		if err == nil && int(value) == id {
			t.Logf("id:%v code:%v pass", id, string(code))
		} else {
			t.Errorf("id:%v code:%v failed", id, string(code))
		}
	}
}

func TestIDCodeTimespan(t *testing.T) {
	for _, id := range []int64{0, 1, 10, 100, -10, 179846308, 1798463080, 1798463081, math.MaxInt64, math.MinInt64} {
		code := GenCodeReverse(id)
		n, err := CodeToIDReverse(code)
		if err != nil || n != id {
			t.Errorf("id %d code %q got %d, %v", id, code, n, err)
		}
	}
	if GenCodeReverse(179846308) != "HPD02F" {
		t.Error("legacy code changed")
	}
}

func TestBase34Limits(t *testing.T) {
	if n, err := CodeToIDBase34(GenCodeBase34(math.MaxUint64)); n != math.MaxUint64 || err != nil {
		t.Fatal(n, err)
	}
	for _, code := range []string{"", "I", "ZZZZZZZZZZZZZ"} {
		if _, err := CodeToIDBase34([]byte(code)); err == nil {
			t.Error(code)
		}
	}
}
