// Package grpcstop bounds the time spent draining active gRPC streams.
package grpcstop

import (
	"context"

	"google.golang.org/grpc"
)

func Shutdown(ctx context.Context, server *grpc.Server) {
	if server == nil {
		return
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		server.GracefulStop()
	}()
	select {
	case <-done:
	case <-ctx.Done():
		server.Stop()
	}
}
