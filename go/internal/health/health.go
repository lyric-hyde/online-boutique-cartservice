// Package health implements the grpc.health.v1.Health service so that
// Kubernetes liveness/readiness probes and the Online Boutique probes
// used by the C# service keep working unchanged.
package health

import (
	"context"

	"github.com/lyric-hyde/online-boutique-cartservice/internal/store"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
)

// Service implements grpc.health.v1.Health using store.Ping().
type Service struct {
	healthpb.UnimplementedHealthServer
	store store.CartStore
}

// New returns a Health service wrapping s.
func New(s store.CartStore) *Service { return &Service{store: s} }

func (h *Service) Check(ctx context.Context, _ *healthpb.HealthCheckRequest) (*healthpb.HealthCheckResponse, error) {
	status := healthpb.HealthCheckResponse_NOT_SERVING
	if h.store.Ping(ctx) {
		status = healthpb.HealthCheckResponse_SERVING
	}
	return &healthpb.HealthCheckResponse{Status: status}, nil
}

// Watch is not implemented by the C# service; we return UNIMPLEMENTED rather
// than a streaming response so behavior matches the C# surface.
func (h *Service) Watch(_ *healthpb.HealthCheckRequest, _ healthpb.Health_WatchServer) error {
	return status.Error(12 /* codes.Unimplemented */, "watch is not supported")
}
