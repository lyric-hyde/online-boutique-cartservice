package store

import (
	"context"
	"sync"

	pb "github.com/lyric-hyde/online-boutique-cartservice/internal/genproto/hipstershop"
	"google.golang.org/protobuf/proto"
)

// InMemoryCartStore is a concurrency-safe in-memory implementation of CartStore.
// Used when no backend environment variables are set (matches the C# default
// of AddDistributedMemoryCache).
type InMemoryCartStore struct {
	mu    sync.RWMutex
	carts map[string]*pb.Cart
}

// NewInMemory returns an empty in-memory cart store.
func NewInMemory() *InMemoryCartStore {
	return &InMemoryCartStore{carts: make(map[string]*pb.Cart)}
}

func (s *InMemoryCartStore) AddItem(_ context.Context, userID, productID string, quantity int32) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	cart, ok := s.carts[userID]
	if !ok {
		cart = &pb.Cart{UserId: userID}
	}
	for _, item := range cart.Items {
		if item.ProductId == productID {
			item.Quantity += quantity
			s.carts[userID] = cart
			return nil
		}
	}
	cart.Items = append(cart.Items, &pb.CartItem{ProductId: productID, Quantity: quantity})
	s.carts[userID] = cart
	return nil
}

func (s *InMemoryCartStore) GetCart(_ context.Context, userID string) (*pb.Cart, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if cart, ok := s.carts[userID]; ok {
		return proto.Clone(cart).(*pb.Cart), nil
	}
	return &pb.Cart{}, nil
}

func (s *InMemoryCartStore) EmptyCart(_ context.Context, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.carts[userID] = &pb.Cart{}
	return nil
}

func (s *InMemoryCartStore) Ping(_ context.Context) bool { return true }
