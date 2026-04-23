# online-boutique-cartservice

**Language:** Go 1.22

Stores items in a user's shopping cart and serves them over gRPC. One of
twelve microservices in the Online Boutique demo platform.

## Backends

The service selects a cart store at startup from environment variables,
matching the original .NET precedence:

| Priority | Trigger env var | Backend |
|---|---|---|
| 1 | `REDIS_ADDR` | Redis (`IDistributedCache` hash schema preserved) |
| 2 | `SPANNER_PROJECT` or `SPANNER_CONNECTION_STRING` | Cloud Spanner |
| 3 | `ALLOYDB_PRIMARY_IP` | AlloyDB / Postgres |
| 4 | (none) | In-memory |

Listen address: `LISTEN_ADDR`, else `:$PORT`, else `:7070`.

## Build and run

```bash
go build ./cmd/cartservice
REDIS_ADDR=localhost:6379 ./cartservice
```

Docker:

```bash
docker build -t cartservice:go .
docker run --rm -p 7070:7070 -e REDIS_ADDR=redis:6379 cartservice:go
```

## Tests

```bash
go test ./...                       # unit tests
go test -tags=integration ./...     # + Redis testcontainers integration test
```

The integration test brings up a throwaway Redis container and verifies that
the Go store uses the same Redis HASH schema (`HSET key data <payload>`) as
the .NET `IDistributedCache`, so cart data written by either implementation
is readable by the other.

## Wire contract

- gRPC service: `hipstershop.CartService` (`AddItem` / `GetCart` / `EmptyCart`).
- Health: `grpc.health.v1.Health/Check`.
- Proto: [`protos/Cart.proto`](protos/Cart.proto). Unchanged since the
  .NET implementation - no client changes needed for the migration.

## Attribution

Originally part of
[GoogleCloudPlatform/microservices-demo](https://github.com/GoogleCloudPlatform/microservices-demo),
licensed under the Apache License, Version 2.0.
