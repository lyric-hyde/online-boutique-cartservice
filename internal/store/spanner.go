package store

import (
	"context"
	"fmt"
	"os"

	"cloud.google.com/go/spanner"
	pb "github.com/lyric-hyde/online-boutique-cartservice/internal/genproto/hipstershop"
	"google.golang.org/api/iterator"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Spanner store schema mirrors the C# SpannerCartStore:
//
//	TABLE CartItems (userId STRING, productId STRING, quantity INT64)
//	PRIMARY KEY (userId, productId)
//
// Rows are per-(user, product) with summed quantities; there is no blob
// serialization here. An empty cart means "no rows for user".
const (
	spannerTableName       = "CartItems"
	spannerDefaultInstance = "onlineboutique"
	spannerDefaultDatabase = "carts"
)

// SpannerCartStore implements CartStore against a Cloud Spanner database.
type SpannerCartStore struct {
	client       *spanner.Client
	databaseName string
}

// NewSpanner builds a Spanner cart store from env vars, matching C# precedence:
//
//	SPANNER_CONNECTION_STRING (full DB path) wins if set,
//	otherwise: projects/$SPANNER_PROJECT/instances/$SPANNER_INSTANCE/databases/$SPANNER_DATABASE
//	with SPANNER_INSTANCE defaulting to "onlineboutique" and
//	SPANNER_DATABASE defaulting to "carts".
func NewSpanner(ctx context.Context) (*SpannerCartStore, error) {
	db := os.Getenv("SPANNER_CONNECTION_STRING")
	if db == "" {
		project := os.Getenv("SPANNER_PROJECT")
		if project == "" {
			return nil, fmt.Errorf("spanner: SPANNER_PROJECT or SPANNER_CONNECTION_STRING must be set")
		}
		instance := os.Getenv("SPANNER_INSTANCE")
		if instance == "" {
			instance = spannerDefaultInstance
		}
		database := os.Getenv("SPANNER_DATABASE")
		if database == "" {
			database = spannerDefaultDatabase
		}
		db = fmt.Sprintf("projects/%s/instances/%s/databases/%s", project, instance, database)
	}
	client, err := spanner.NewClient(ctx, db)
	if err != nil {
		return nil, fmt.Errorf("spanner new client: %w", err)
	}
	return &SpannerCartStore{client: client, databaseName: db}, nil
}

func (s *SpannerCartStore) AddItem(ctx context.Context, userID, productID string, quantity int32) error {
	_, err := s.client.ReadWriteTransaction(ctx, func(ctx context.Context, txn *spanner.ReadWriteTransaction) error {
		var current int64
		stmt := spanner.Statement{
			SQL: fmt.Sprintf("SELECT quantity FROM %s WHERE userId = @userId AND productId = @productId", spannerTableName),
			Params: map[string]interface{}{
				"userId":    userID,
				"productId": productID,
			},
		}
		iter := txn.Query(ctx, stmt)
		defer iter.Stop()
		for {
			row, err := iter.Next()
			if err == iterator.Done {
				break
			}
			if err != nil {
				return err
			}
			var q int64
			if err := row.Columns(&q); err != nil {
				return err
			}
			current += q
		}
		return txn.BufferWrite([]*spanner.Mutation{
			spanner.InsertOrUpdateMap(spannerTableName, map[string]interface{}{
				"userId":    userID,
				"productId": productID,
				"quantity":  current + int64(quantity),
			}),
		})
	})
	if err != nil {
		return status.Errorf(codes.FailedPrecondition, "Can't access cart storage at %s. %v", s.databaseName, err)
	}
	return nil
}

func (s *SpannerCartStore) GetCart(ctx context.Context, userID string) (*pb.Cart, error) {
	cart := &pb.Cart{}
	stmt := spanner.Statement{
		SQL: fmt.Sprintf("SELECT productId, quantity FROM %s WHERE userId = @userId", spannerTableName),
		Params: map[string]interface{}{
			"userId": userID,
		},
	}
	iter := s.client.Single().Query(ctx, stmt)
	defer iter.Stop()
	for {
		row, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, status.Errorf(codes.FailedPrecondition, "Can't access cart storage at %s. %v", s.databaseName, err)
		}
		var productID string
		var quantity int64
		if err := row.Columns(&productID, &quantity); err != nil {
			return nil, status.Errorf(codes.FailedPrecondition, "Can't access cart storage at %s. %v", s.databaseName, err)
		}
		// Mirror C#: only populate UserId once we have at least one row.
		cart.UserId = userID
		cart.Items = append(cart.Items, &pb.CartItem{
			ProductId: productID,
			Quantity:  int32(quantity),
		})
	}
	return cart, nil
}

func (s *SpannerCartStore) EmptyCart(ctx context.Context, userID string) error {
	_, err := s.client.ReadWriteTransaction(ctx, func(ctx context.Context, txn *spanner.ReadWriteTransaction) error {
		stmt := spanner.Statement{
			SQL: fmt.Sprintf("DELETE FROM %s WHERE userId = @userId", spannerTableName),
			Params: map[string]interface{}{
				"userId": userID,
			},
		}
		_, err := txn.Update(ctx, stmt)
		return err
	})
	if err != nil {
		return status.Errorf(codes.FailedPrecondition, "Can't access cart storage at %s. %v", s.databaseName, err)
	}
	return nil
}

// Ping mirrors the C# implementation which trivially returns true. A real
// health probe would round-trip a query, but doing so on every check adds
// latency against Spanner billing quota and is not what the C# service does.
func (s *SpannerCartStore) Ping(_ context.Context) bool { return true }
