package buffer

import "testing"

func TestGetBuffer(t *testing.T) {
	pool := &Pool{}
	buf := pool.Get()
	if buf == nil {
		t.Fatal("nil buffer")
	}
	buf.WriteString("payload")
	pool.Put(buf)
	buf2 := pool.Get()
	if buf2 == nil || buf2.Len() != 0 {
		t.Fatal("expected an empty buffer")
	}
}
