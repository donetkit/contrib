package sync_locker

import "github.com/donetkit/contrib-log/glog"

// Locker provides an exclusive lock with optional timeout diagnostics.
type Locker struct{ state lockState }

// Lock waits up to timeout milliseconds, or indefinitely for nonpositive values.
func (l *Locker) Lock(timeout int) (bool, string, string) {
	return l.state.acquire(timeout, writerWeight)
}
func (l *Locker) WaitLock() { l.Lock(0) }
func (l *Locker) Unlock()   { l.state.sem.Release(writerWeight) }

// NewLocker retains the optional logger argument for compatibility.
func NewLocker(_ glog.ILogger) *Locker { return &Locker{} }
