package systemsignal

import (
	"os"
	"os/signal"

	"github.com/donetkit/contrib/server"
)

// Wait stops listening as soon as a shutdown signal or a local request arrives.
func Wait(exit <-chan struct{}) os.Signal {
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, shutdownSignals...)
	defer signal.Stop(sig)
	select {
	case quit := <-sig:
		return quit
	case <-exit:
		return nil
	}
}

func HookSignals(host server.IService) {
	host.StopNotify(Wait(nil))
	host.Shutdown()
}
