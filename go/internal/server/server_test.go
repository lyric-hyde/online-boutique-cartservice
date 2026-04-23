package server

import (
	"context"
	"net"
	"testing"

	pb "github.com/lyric-hyde/online-boutique-cartservice/internal/genproto/hipstershop"
	"github.com/lyric-hyde/online-boutique-cartservice/internal/store"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

// dial sets up an in-process gRPC server backed by an in-memory store and
// returns a ready CartServiceClient. Matches the C# xunit TestServer pattern
// in tests/CartServiceTests.cs.
func dial(t *testing.T) (pb.CartServiceClient, func()) {
	t.Helper()
	lis := bufconn.Listen(1 << 20)
	s := grpc.NewServer()
	pb.RegisterCartServiceServer(s, New(store.NewInMemory()))
	go func() { _ = s.Serve(lis) }()

	conn, err := grpc.NewClient(
		"passthrough:bufnet",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(_ context.Context, _ string) (net.Conn, error) { return lis.Dial() }),
	)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	return pb.NewCartServiceClient(conn), func() {
		_ = conn.Close()
		s.Stop()
	}
}

// Mirrors C# CartServiceTests.GetItem_NoAddItemBefore_EmptyCartReturned.
func TestGetCart_NoPriorAdd_ReturnsEmpty(t *testing.T) {
	client, cleanup := dial(t)
	defer cleanup()

	cart, err := client.GetCart(context.Background(), &pb.GetCartRequest{UserId: "u-new"})
	if err != nil {
		t.Fatalf("GetCart: %v", err)
	}
	if cart == nil {
		t.Fatal("cart is nil")
	}
	if len(cart.Items) != 0 {
		t.Fatalf("expected empty, got %d items", len(cart.Items))
	}
}

// Mirrors C# CartServiceTests.AddItem_ItemExists_Updated.
func TestAddItem_SameProductTwice_QuantitySums(t *testing.T) {
	client, cleanup := dial(t)
	defer cleanup()
	ctx := context.Background()
	req := &pb.AddItemRequest{UserId: "u1", Item: &pb.CartItem{ProductId: "1", Quantity: 1}}
	if _, err := client.AddItem(ctx, req); err != nil {
		t.Fatalf("AddItem 1: %v", err)
	}
	if _, err := client.AddItem(ctx, req); err != nil {
		t.Fatalf("AddItem 2: %v", err)
	}
	cart, err := client.GetCart(ctx, &pb.GetCartRequest{UserId: "u1"})
	if err != nil {
		t.Fatalf("GetCart: %v", err)
	}
	if len(cart.Items) != 1 {
		t.Fatalf("want 1 item, got %d", len(cart.Items))
	}
	if cart.Items[0].Quantity != 2 {
		t.Fatalf("want qty=2, got %d", cart.Items[0].Quantity)
	}
}

// Mirrors C# CartServiceTests.AddItem_New_Inserted.
func TestAddItem_NewThenEmpty(t *testing.T) {
	client, cleanup := dial(t)
	defer cleanup()
	ctx := context.Background()
	if _, err := client.AddItem(ctx, &pb.AddItemRequest{
		UserId: "u2", Item: &pb.CartItem{ProductId: "1", Quantity: 1},
	}); err != nil {
		t.Fatalf("AddItem: %v", err)
	}
	cart, _ := client.GetCart(ctx, &pb.GetCartRequest{UserId: "u2"})
	if len(cart.Items) != 1 {
		t.Fatalf("want 1 item, got %d", len(cart.Items))
	}
	if _, err := client.EmptyCart(ctx, &pb.EmptyCartRequest{UserId: "u2"}); err != nil {
		t.Fatalf("EmptyCart: %v", err)
	}
	cart, _ = client.GetCart(ctx, &pb.GetCartRequest{UserId: "u2"})
	if len(cart.Items) != 0 {
		t.Fatalf("want empty after EmptyCart, got %d items", len(cart.Items))
	}
}
