package grpcstop

import (
	"context"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	pb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/test/bufconn"
)

func TestShutdownWithOpenStream(t *testing.T) {
	lis := bufconn.Listen(1 << 20)
	s := grpc.NewServer()
	defer s.Stop()
	pb.RegisterHealthServer(s, health.NewServer())
	go func() { _ = s.Serve(lis) }()
	conn, err := grpc.NewClient("passthrough:///test", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	stream, err := pb.NewHealthClient(conn).Watch(ctx, &pb.HealthCheckRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = stream.Recv(); err != nil {
		t.Fatal(err)
	}
	deadline, stop := context.WithTimeout(ctx, 50*time.Millisecond)
	defer stop()
	Shutdown(deadline, s)
	if ctx.Err() != nil || deadline.Err() == nil {
		t.Fatal("did not enforce graceful shutdown deadline")
	}
	if _, err = stream.Recv(); err == nil {
		t.Fatal("active stream remained open")
	}
}
