// Command cartservice is the gRPC server entry point for the Online Boutique
// cart microservice. It is a Go port of the original C# cartservice.
//
// Environment contract (matches the C# Startup.cs precedence):
//
//	REDIS_ADDR                -> use RedisCartStore (preferred)
//	SPANNER_PROJECT or
//	SPANNER_CONNECTION_STRING -> use SpannerCartStore
//	ALLOYDB_PRIMARY_IP        -> use AlloyDBCartStore
//	(none of the above)       -> InMemoryCartStore
//
// Listen address resolution (backwards-compat + spec):
//
//	LISTEN_ADDR wins,
//	else :$PORT if set,
//	else :7070 (the port the C# image has always exposed).
package main

import (
	"context"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/lyric-hyde/online-boutique-cartservice/internal/genproto/hipstershop"
	"github.com/lyric-hyde/online-boutique-cartservice/internal/health"
	"github.com/lyric-hyde/online-boutique-cartservice/internal/server"
	"github.com/lyric-hyde/online-boutique-cartservice/internal/store"
	"google.golang.org/grpc"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := selectStore(ctx, logger)
	if err != nil {
		logger.Error("failed to initialize cart store", "err", err)
		os.Exit(1)
	}

	addr := listenAddr()
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		logger.Error("listen failed", "addr", addr, "err", err)
		os.Exit(1)
	}

	grpcServer := grpc.NewServer()
	hipstershop.RegisterCartServiceServer(grpcServer, server.New(st))
	healthpb.RegisterHealthServer(grpcServer, health.New(st))
	reflection.Register(grpcServer)

	logger.Info("cartservice listening", "addr", addr, "store", storeName(st))

	serveErr := make(chan error, 1)
	go func() { serveErr <- grpcServer.Serve(lis) }()

	select {
	case err := <-serveErr:
		logger.Error("grpc server exited", "err", err)
		os.Exit(1)
	case <-ctx.Done():
		logger.Info("shutdown signal received, draining")
		stopped := make(chan struct{})
		go func() {
			grpcServer.GracefulStop()
			close(stopped)
		}()
		select {
		case <-stopped:
			logger.Info("graceful shutdown complete")
		case <-time.After(15 * time.Second):
			logger.Warn("graceful shutdown timed out, forcing stop")
			grpcServer.Stop()
		}
	}
}

func listenAddr() string {
	if v := os.Getenv("LISTEN_ADDR"); v != "" {
		return v
	}
	if p := os.Getenv("PORT"); p != "" {
		return ":" + p
	}
	return ":7070"
}

// selectStore mirrors the C# ConfigureServices backend-selection precedence
// in Startup.cs so existing deployments keep picking the same backend.
func selectStore(ctx context.Context, logger *slog.Logger) (store.CartStore, error) {
	switch {
	case os.Getenv("REDIS_ADDR") != "":
		logger.Info("using Redis cart store", "addr", os.Getenv("REDIS_ADDR"))
		return store.NewRedis(ctx, os.Getenv("REDIS_ADDR"))
	case os.Getenv("SPANNER_PROJECT") != "" || os.Getenv("SPANNER_CONNECTION_STRING") != "":
		logger.Info("using Spanner cart store")
		return store.NewSpanner(ctx)
	case os.Getenv("ALLOYDB_PRIMARY_IP") != "":
		logger.Info("using AlloyDB cart store")
		return store.NewAlloyDB(ctx)
	default:
		logger.Info("no backend env vars set; using in-memory cart store")
		return store.NewInMemory(), nil
	}
}

func storeName(s store.CartStore) string {
	switch s.(type) {
	case *store.RedisCartStore:
		return "redis"
	case *store.SpannerCartStore:
		return "spanner"
	case *store.AlloyDBCartStore:
		return "alloydb"
	case *store.InMemoryCartStore:
		return "inmemory"
	default:
		return "unknown"
	}
}
