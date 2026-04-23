package store

import (
	"context"
	"sync"
	"testing"
)

func TestInMemory_GetEmpty(t *testing.T) {
	s := NewInMemory()
	cart, err := s.GetCart(context.Background(), "u1")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(cart.Items) != 0 {
		t.Fatalf("expected 0 items, got %d", len(cart.Items))
	}
}

func TestInMemory_AddItem_TableDriven(t *testing.T) {
	cases := []struct {
		name   string
		ops    []struct{ productID string; qty int32 }
		wantQs map[string]int32
	}{
		{
			name: "single_add",
			ops: []struct{ productID string; qty int32 }{
				{"p1", 1},
			},
			wantQs: map[string]int32{"p1": 1},
		},
		{
			name: "same_product_merges",
			ops: []struct{ productID string; qty int32 }{
				{"p1", 1}, {"p1", 2}, {"p1", 3},
			},
			wantQs: map[string]int32{"p1": 6},
		},
		{
			name: "multiple_products",
			ops: []struct{ productID string; qty int32 }{
				{"p1", 1}, {"p2", 2}, {"p1", 4},
			},
			wantQs: map[string]int32{"p1": 5, "p2": 2},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := NewInMemory()
			ctx := context.Background()
			for _, op := range tc.ops {
				if err := s.AddItem(ctx, "u", op.productID, op.qty); err != nil {
					t.Fatalf("AddItem: %v", err)
				}
			}
			cart, err := s.GetCart(ctx, "u")
			if err != nil {
				t.Fatalf("GetCart: %v", err)
			}
			got := map[string]int32{}
			for _, it := range cart.Items {
				got[it.ProductId] = it.Quantity
			}
			if len(got) != len(tc.wantQs) {
				t.Fatalf("items count: want %v, got %v", tc.wantQs, got)
			}
			for k, v := range tc.wantQs {
				if got[k] != v {
					t.Errorf("product %s: want qty=%d, got %d", k, v, got[k])
				}
			}
		})
	}
}

func TestInMemory_EmptyCart(t *testing.T) {
	s := NewInMemory()
	ctx := context.Background()
	_ = s.AddItem(ctx, "u1", "p1", 5)
	if err := s.EmptyCart(ctx, "u1"); err != nil {
		t.Fatalf("EmptyCart: %v", err)
	}
	cart, _ := s.GetCart(ctx, "u1")
	if len(cart.Items) != 0 {
		t.Fatalf("expected empty cart, got %d items", len(cart.Items))
	}
}

func TestInMemory_Concurrent(t *testing.T) {
	s := NewInMemory()
	ctx := context.Background()
	var wg sync.WaitGroup
	const N = 50
	wg.Add(N)
	for i := 0; i < N; i++ {
		go func() {
			defer wg.Done()
			_ = s.AddItem(ctx, "u", "p1", 1)
		}()
	}
	wg.Wait()
	cart, _ := s.GetCart(ctx, "u")
	if len(cart.Items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(cart.Items))
	}
	if cart.Items[0].Quantity != N {
		t.Fatalf("expected qty=%d, got %d", N, cart.Items[0].Quantity)
	}
}

func TestInMemory_Ping(t *testing.T) {
	if !NewInMemory().Ping(context.Background()) {
		t.Fatal("Ping() should return true")
	}
}
