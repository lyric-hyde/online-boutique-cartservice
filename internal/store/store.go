// Package store defines the CartStore interface and shared types used by
// all cart-store backends (in-memory, Redis, Spanner, AlloyDB).
//
// The interface mirrors the C# ICartStore interface 1:1 so that the gRPC
// server layer is backend-agnostic.
package store

import (
	"context"

	pb "github.com/lyric-hyde/online-boutique-cartservice/internal/genproto/hipstershop"
)

// CartStore is the persistence contract for the cart service.
//
// Semantics mirror the C# implementation:
//   - GetCart on a user with no prior data returns an empty *pb.Cart, not an error.
//   - AddItem merges quantities for an existing product_id.
//   - EmptyCart writes an empty cart for the user (C# writes an empty serialized
//     Cart, we do the same so GetCart on a freshly emptied user still returns
//     an empty cart rather than "not found").
//   - Ping is used by the gRPC health service and should return false only if
//     the backend is verifiably unreachable.
type CartStore interface {
	AddItem(ctx context.Context, userID, productID string, quantity int32) error
	GetCart(ctx context.Context, userID string) (*pb.Cart, error)
	EmptyCart(ctx context.Context, userID string) error
	Ping(ctx context.Context) bool
}
