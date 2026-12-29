package sync_locker

import "testing"

func TestConcurrentReaders(t *testing.T) {
	var l RWLocker
	l.WaitRLock()
	if ok, _, _ := l.RLock(50); !ok {
		t.Fatal("second reader blocked")
	}
	l.RUnlock()
	if ok, prev, cur := l.Lock(5); ok || prev == "" || cur == "" {
		t.Fatal("expected writer timeout with stacks")
	}
	l.RUnlock()
	if ok, _, _ := l.Lock(50); !ok {
		t.Fatal("writer blocked")
	}
	if ok, _, _ := l.RLock(5); ok {
		t.Fatal("reader overlapped writer")
	}
	l.Unlock()
}
