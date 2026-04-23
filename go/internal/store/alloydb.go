package store

import (
	"context"
	"fmt"
	"os"
	"strings"

	secretmanager "cloud.google.com/go/secretmanager/apiv1"
	smpb "cloud.google.com/go/secretmanager/apiv1/secretmanagerpb"
	pb "github.com/lyric-hyde/online-boutique-cartservice/internal/genproto/hipstershop"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// AlloyDBCartStore implements CartStore against an AlloyDB (PostgreSQL-wire)
// instance. Schema matches the C# version:
//
//	CREATE TABLE <tableName> (
//	    userId    TEXT,
//	    productId TEXT,
//	    quantity  INTEGER,
//	    PRIMARY KEY (userId, productId)
//	);
type AlloyDBCartStore struct {
	pool      *pgxpool.Pool
	tableName string
}

// NewAlloyDB resolves the AlloyDB password from Google Secret Manager (using
// PROJECT_ID + ALLOYDB_SECRET_NAME) and connects to the primary IP. This
// mirrors the C# constructor verbatim.
func NewAlloyDB(ctx context.Context) (*AlloyDBCartStore, error) {
	projectID := os.Getenv("PROJECT_ID")
	secretID := os.Getenv("ALLOYDB_SECRET_NAME")
	primaryIP := os.Getenv("ALLOYDB_PRIMARY_IP")
	dbName := os.Getenv("ALLOYDB_DATABASE_NAME")
	tableName := os.Getenv("ALLOYDB_TABLE_NAME")
	if projectID == "" || secretID == "" || primaryIP == "" || dbName == "" || tableName == "" {
		return nil, fmt.Errorf("alloydb: PROJECT_ID, ALLOYDB_SECRET_NAME, ALLOYDB_PRIMARY_IP, ALLOYDB_DATABASE_NAME, ALLOYDB_TABLE_NAME must all be set")
	}

	password, err := fetchSecret(ctx, projectID, secretID)
	if err != nil {
		return nil, fmt.Errorf("alloydb: fetch secret: %w", err)
	}

	// See C# AlloyDBCartStore TODO: we use the superuser "postgres" to match.
	dsn := fmt.Sprintf("host=%s user=postgres password=%s dbname=%s sslmode=disable",
		primaryIP, password, dbName)
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("alloydb: pgxpool: %w", err)
	}
	return &AlloyDBCartStore{pool: pool, tableName: tableName}, nil
}

func fetchSecret(ctx context.Context, projectID, secretID string) (string, error) {
	client, err := secretmanager.NewClient(ctx)
	if err != nil {
		return "", err
	}
	defer client.Close()
	name := fmt.Sprintf("projects/%s/secrets/%s/versions/latest", projectID, secretID)
	res, err := client.AccessSecretVersion(ctx, &smpb.AccessSecretVersionRequest{Name: name})
	if err != nil {
		return "", err
	}
	return strings.TrimRight(string(res.Payload.Data), "\r\n"), nil
}

func (a *AlloyDBCartStore) AddItem(ctx context.Context, userID, productID string, quantity int32) error {
	// Read current quantity, then INSERT ... ON CONFLICT. C# is identical.
	var current int32
	row := a.pool.QueryRow(ctx,
		fmt.Sprintf("SELECT COALESCE(SUM(quantity), 0) FROM %s WHERE userId=$1 AND productId=$2", a.tableName),
		userID, productID)
	if err := row.Scan(&current); err != nil {
		return a.wrap(err)
	}
	total := current + quantity
	_, err := a.pool.Exec(ctx,
		fmt.Sprintf(`INSERT INTO %s (userId, productId, quantity) VALUES ($1, $2, $3)
			ON CONFLICT (userId, productId) DO UPDATE SET quantity = EXCLUDED.quantity`, a.tableName),
		userID, productID, total)
	if err != nil {
		return a.wrap(err)
	}
	return nil
}

func (a *AlloyDBCartStore) GetCart(ctx context.Context, userID string) (*pb.Cart, error) {
	// C# sets UserId unconditionally, we preserve that to match wire behavior.
	cart := &pb.Cart{UserId: userID}
	rows, err := a.pool.Query(ctx,
		fmt.Sprintf("SELECT productId, quantity FROM %s WHERE userId=$1", a.tableName),
		userID)
	if err != nil {
		return nil, a.wrap(err)
	}
	defer rows.Close()
	for rows.Next() {
		var productID string
		var quantity int32
		if err := rows.Scan(&productID, &quantity); err != nil {
			return nil, a.wrap(err)
		}
		cart.Items = append(cart.Items, &pb.CartItem{ProductId: productID, Quantity: quantity})
	}
	if err := rows.Err(); err != nil {
		return nil, a.wrap(err)
	}
	return cart, nil
}

func (a *AlloyDBCartStore) EmptyCart(ctx context.Context, userID string) error {
	_, err := a.pool.Exec(ctx,
		fmt.Sprintf("DELETE FROM %s WHERE userId=$1", a.tableName),
		userID)
	if err != nil {
		return a.wrap(err)
	}
	return nil
}

func (a *AlloyDBCartStore) Ping(_ context.Context) bool { return true }

// wrap mirrors the C# error contract for AlloyDB:
//
//	"Unable to access cart storage due to an internal error. <ex>"
func (a *AlloyDBCartStore) wrap(err error) error {
	return status.Errorf(codes.FailedPrecondition, "Unable to access cart storage due to an internal error. %v", err)
}
