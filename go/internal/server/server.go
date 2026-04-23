// Package server implements the hipstershop.CartService gRPC service.
package server

import (
	"context"

	pb "github.com/lyric-hyde/online-boutique-cartservice/internal/genproto/hipstershop"
	"github.com/lyric-hyde/online-boutique-cartservice/internal/store"
)

// Server adapts a store.CartStore to the generated gRPC server interface.
// It is a thin translation layer: the store is responsible for all business
// logic and error semantics (matching the C# CartService.cs which likewise
// delegates directly to ICartStore).
type Server struct {
	pb.UnimplementedCartServiceServer
	store store.CartStore
}

// New returns a gRPC handler backed by the given store.
func New(s store.CartStore) *Server { return &Server{store: s} }

func (s *Server) AddItem(ctx context.Context, req *pb.AddItemRequest) (*pb.Empty, error) {
	if err := s.store.AddItem(ctx, req.GetUserId(), req.GetItem().GetProductId(), req.GetItem().GetQuantity()); err != nil {
		return nil, err
	}
	return &pb.Empty{}, nil
}

func (s *Server) GetCart(ctx context.Context, req *pb.GetCartRequest) (*pb.Cart, error) {
	return s.store.GetCart(ctx, req.GetUserId())
}

func (s *Server) EmptyCart(ctx context.Context, req *pb.EmptyCartRequest) (*pb.Empty, error) {
	if err := s.store.EmptyCart(ctx, req.GetUserId()); err != nil {
		return nil, err
	}
	return &pb.Empty{}, nil
}
