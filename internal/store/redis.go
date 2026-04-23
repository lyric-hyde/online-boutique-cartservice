package store

import (
	"context"
	"errors"
	"fmt"

	pb "github.com/lyric-hyde/online-boutique-cartservice/internal/genproto/hipstershop"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

// The .NET Microsoft.Extensions.Caching.StackExchangeRedis implementation
// stores every IDistributedCache entry as a Redis HASH with these fields:
//
//	data     : raw payload bytes
//	absexp   : absolute expiration ticks (or -1)
//	sldexp   : sliding expiration ticks (or -1)
//
// The cartservice C# code calls IDistributedCache.GetAsync / SetAsync without
// any expiration, so `absexp` and `sldexp` are always -1 and the only field
// that carries information is `data`. To preserve wire compatibility with
// existing cart data written by the .NET service, we read/write the same
// hash field here rather than using plain Redis GET/SET.
const redisDataField = "data"

// RedisCartStore persists carts to Redis using the same hash schema as the
// .NET IDistributedCache so existing cart data written by the C# service
// remains readable after cutover.
type RedisCartStore struct {
	rdb *redis.Client
}

// NewRedis connects to Redis at addr and pings it. addr follows the
// StackExchange.Redis connection-string format (host:port).
func NewRedis(ctx context.Context, addr string) (*RedisCartStore, error) {
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	if err := rdb.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("redis ping: %w", err)
	}
	return &RedisCartStore{rdb: rdb}, nil
}

// NewRedisFromClient wraps an existing redis client (used by tests).
func NewRedisFromClient(rdb *redis.Client) *RedisCartStore {
	return &RedisCartStore{rdb: rdb}
}

func (r *RedisCartStore) GetCart(ctx context.Context, userID string) (*pb.Cart, error) {
	b, err := r.rdb.HGet(ctx, userID, redisDataField).Bytes()
	if errors.Is(err, redis.Nil) {
		return &pb.Cart{}, nil
	}
	if err != nil {
		return nil, status.Errorf(codes.FailedPrecondition, "Can't access cart storage. %v", err)
	}
	var cart pb.Cart
	if err := proto.Unmarshal(b, &cart); err != nil {
		return nil, status.Errorf(codes.FailedPrecondition, "Can't access cart storage. %v", err)
	}
	return &cart, nil
}

func (r *RedisCartStore) AddItem(ctx context.Context, userID, productID string, quantity int32) error {
	cart, err := r.GetCart(ctx, userID)
	if err != nil {
		return err
	}
	if cart.UserId == "" {
		cart.UserId = userID
	}
	found := false
	for _, item := range cart.Items {
		if item.ProductId == productID {
			item.Quantity += quantity
			found = true
			break
		}
	}
	if !found {
		cart.Items = append(cart.Items, &pb.CartItem{ProductId: productID, Quantity: quantity})
	}
	return r.writeCart(ctx, userID, cart)
}

func (r *RedisCartStore) EmptyCart(ctx context.Context, userID string) error {
	return r.writeCart(ctx, userID, &pb.Cart{})
}

func (r *RedisCartStore) writeCart(ctx context.Context, userID string, cart *pb.Cart) error {
	b, err := proto.Marshal(cart)
	if err != nil {
		return status.Errorf(codes.FailedPrecondition, "Can't access cart storage. %v", err)
	}
	if err := r.rdb.HSet(ctx, userID, redisDataField, b).Err(); err != nil {
		return status.Errorf(codes.FailedPrecondition, "Can't access cart storage. %v", err)
	}
	return nil
}

func (r *RedisCartStore) Ping(ctx context.Context) bool {
	return r.rdb.Ping(ctx).Err() == nil
}
