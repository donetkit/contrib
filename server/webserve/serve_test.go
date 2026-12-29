package webserve

import (
	"net/http"
	"testing"
	"time"
)

func TestShutdownReturnsFromRun(t *testing.T) {
	custom := &http.Server{ReadTimeout: time.Second}
	s := New(WithHost("127.0.0.1"), WithPort(0), WithHttpServer(custom))
	done := make(chan struct{})
	go func() { defer close(done); s.Run() }()
	s.Shutdown()
	s.Shutdown()
	select {
	case <-done:
		if s.httpServer != custom || custom.ReadTimeout != time.Second || custom.ReadHeaderTimeout <= 0 {
			t.Fatal("server settings not applied")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not return")
	}
}
