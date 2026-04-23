//go:build integration

package store

import (
	"context"
	"testing"
	"time"

	pb "github.com/lyric-hyde/online-boutique-cartservice/internal/genproto/hipstershop"
	"github.com/redis/go-redis/v9"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
	"google.golang.org/protobuf/proto"
)

// TestRedis_RoundTrip_SchemaCompat verifies that:
//  1. A cart written through the Go RedisCartStore can be read back as a valid Cart.
//  2. The underlying Redis key is a HASH with the exact field name `data`
//     used by the .NET IDistributedCache implementation (so cart data written
//     by the C# service remains readable by this Go version, and vice versa).
func TestRedis_RoundTrip_SchemaCompat(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	container, err := tcredis.Run(ctx, "redis:7-alpine")
	if err != nil {
		t.Fatalf("start redis container: %v", err)
	}
	defer func() { _ = container.Terminate(ctx) }()

	endpoint, err := container.Endpoint(ctx, "")
	if err != nil {
		t.Fatalf("container endpoint: %v", err)
	}
	rawClient := redis.NewClient(&redis.Options{Addr: endpoint})
	defer rawClient.Close()

	st, err := NewRedis(ctx, endpoint)
	if err != nil {
		t.Fatalf("NewRedis: %v", err)
	}

	userID := "user-42"
	if err := st.AddItem(ctx, userID, "p1", 2); err != nil {
		t.Fatalf("AddItem p1: %v", err)
	}
	if err := st.AddItem(ctx, userID, "p2", 3); err != nil {
		t.Fatalf("AddItem p2: %v", err)
	}
	if err := st.AddItem(ctx, userID, "p1", 1); err != nil {
		t.Fatalf("AddItem p1 second: %v", err)
	}

	cart, err := st.GetCart(ctx, userID)
	if err != nil {
		t.Fatalf("GetCart: %v", err)
	}
	if cart.UserId != userID {
		t.Fatalf("want user id %q, got %q", userID, cart.UserId)
	}
	qty := map[string]int32{}
	for _, it := range cart.Items {
		qty[it.ProductId] = it.Quantity
	}
	if qty["p1"] != 3 || qty["p2"] != 3 {
		t.Fatalf("quantities wrong: %v", qty)
	}

	keyType, err := rawClient.Type(ctx, userID).Result()
	if err != nil {
		t.Fatalf("TYPE: %v", err)
	}
	if keyType != "hash" {
		t.Fatalf("expected redis key type 'hash' (to match .NET IDistributedCache), got %q", keyType)
	}

	raw, err := rawClient.HGet(ctx, userID, "data").Bytes()
	if err != nil {
		t.Fatalf("HGET data: %v", err)
	}
	var decoded pb.Cart
	if err := proto.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.UserId != userID || len(decoded.Items) != 2 {
		t.Fatalf("decoded payload mismatch: %+v", &decoded)
	}

	// Simulate a pre-existing cart written by the C# service (raw HSET into
	// field `data`), then read via the Go store.
	existingUser := "legacy-user"
	legacy := &pb.Cart{UserId: existingUser, Items: []*pb.CartItem{{ProductId: "legacy", Quantity: 7}}}
	legacyBytes, _ := proto.Marshal(legacy)
	if err := rawClient.HSet(ctx, existingUser, "data", legacyBytes, "absexp", -1, "sldexp", -1).Err(); err != nil {
		t.Fatalf("HSET legacy: %v", err)
	}
	got, err := st.GetCart(ctx, existingUser)
	if err != nil {
		t.Fatalf("GetCart legacy: %v", err)
	}
	if got.UserId != existingUser || len(got.Items) != 1 || got.Items[0].Quantity != 7 {
		t.Fatalf("legacy roundtrip mismatch: %+v", got)
	}

	if err := st.EmptyCart(ctx, userID); err != nil {
		t.Fatalf("EmptyCart: %v", err)
	}
	empty, _ := st.GetCart(ctx, userID)
	if len(empty.Items) != 0 {
		t.Fatalf("EmptyCart left items: %d", len(empty.Items))
	}
}
