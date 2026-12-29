package sync_locker

import "github.com/donetkit/contrib-log/glog"

// RWLocker permits multiple readers or one exclusive writer.
// Timeouts are in milliseconds. Nonpositive values wait indefinitely.
type RWLocker struct{ state lockState }

func (l *RWLocker) Lock(timeout int) (bool, string, string) {
	return l.state.acquire(timeout, writerWeight)
}
func (l *RWLocker) WaitLock()                                { l.Lock(0) }
func (l *RWLocker) Unlock()                                  { l.state.sem.Release(writerWeight) }
func (l *RWLocker) RLock(timeout int) (bool, string, string) { return l.state.acquire(timeout, 1) }
func (l *RWLocker) WaitRLock()                               { l.RLock(0) }
func (l *RWLocker) RUnlock()                                 { l.state.sem.Release(1) }
func NewRWLocker(_ glog.Logger) *RWLocker                    { return &RWLocker{} }
