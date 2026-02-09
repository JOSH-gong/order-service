# Order Service (Go) — Memory + MySQL + Redis Cache + Event Bus

A small, production-style **Order Service** built in **Go** using the standard `net/http` stack and a clean handler/service split.  
It supports **in-memory mode** for fast local development, plus a **MySQL-backed** implementation with an optional **Redis cache** (cache-aside) and an internal **event bus** that logs order lifecycle events.

---

## Highlights

### API + Architecture
- Standard library HTTP server (`net/http`) with clear **handler → service** separation.
- Domain model: `Order { id, user_id, amount, status, created_at, updated_at }`.
- Consistent error mapping:
  - `404 Not Found` → order does not exist
  - `409 Conflict` → invalid state transition (e.g., cancel twice)

### Storage Implementations
- **MemoryOrderService**
  - Fast local mode with minimal dependencies.
  - Mirrors MySQL transition semantics (repeat cancel returns `invalid transition`).

- **MySQLOrderService**
  - Uses `database/sql` + `go-sql-driver/mysql`.
  - Cancel uses a guarded update:
    - `UPDATE ... WHERE id=? AND status='PENDING'`
  - Distinguishes “not found” vs “invalid transition”.

### Redis Cache (MySQL path only)
- Cache key format: `order:{id}`
- Cache-aside reads for `GET /orders/{id}`:
  - cache miss → DB read → best-effort set with TTL
  - cache hit → serve cached value
- Best-effort cache invalidation after **Create** and **Cancel**
- Cache logs:
  - `[cache] miss key=order:{id}`
  - `[cache] hit key=order:{id}`

### Internal Event Bus
- Buffered in-process event bus (`chan OrderEvent`, default size 100).
- Worker goroutine logs events:
  - `[event] type=OrderCreated order_id=... ts=...`
  - `[event] type=OrderCancelled order_id=... ts=...`
- Non-blocking publish; logs drops if the buffer is full:
  - `[event] drop type=... order_id=... reason=buffer_full`

---

## API Endpoints

### Health
- `GET /healthz` → `ok`

### Create an order
- `POST /orders`

Request body:
```json
{ "user_id": "u1", "amount": 100 }
```

### Get an order
- `GET /orders/{id}`

### Cancel an order
- `POST /orders/{id}/cancel`

Behavior:
- First cancel succeeds → order becomes `CANCELLED`
- Second cancel → `409 Conflict` with body `invalid transition`
- Cancel non-existent → `404 Not Found` with body `order not found`

---

## Project Structure

```
cmd/server/                  # server entrypoint
internal/http/handler/        # net/http handlers (routing + HTTP mapping)
internal/service/             # business logic + backends (memory/mysql) + event bus
internal/cache/               # redis cache wrapper
internal/model/               # domain model + constants
docker-compose.yml            # mysql + redis
```

---

## Prerequisites

- Go (recent version)
- Docker Desktop + Docker Compose

---

## Run (Memory Mode)

If `DB_DSN` is **unset/empty**, the service runs in **memory** mode.

```bash
go run ./cmd/server
```

Expected logs:
```text
order service=memory
listening on :8080
```

---

## Run (MySQL + Redis)

### 1) Start infrastructure

From repo root:

```bash
docker compose up -d
docker compose ps
```

Quick checks:

```bash
docker exec -it order-redis redis-cli ping
# PONG
```

### 2) Initialize database schema (once)

Enter MySQL inside the container:

```bash
docker exec -it order-mysql mysql -uroot -proot orderdb
```

Create table:

```sql
CREATE TABLE IF NOT EXISTS orders (
  id         VARCHAR(64) NOT NULL PRIMARY KEY,
  user_id    VARCHAR(64) NOT NULL,
  amount     BIGINT      NOT NULL,
  status     VARCHAR(32) NOT NULL,
  created_at TIMESTAMP(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at TIMESTAMP(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6)
             ON UPDATE CURRENT_TIMESTAMP(6),
  INDEX idx_user_id_created_at (user_id, created_at)
);
```

### 3) Configure environment variables

#### Windows CMD
```bat
set DB_DSN=root:root@tcp(127.0.0.1:3306)/orderdb?parseTime=true
set REDIS_ADDR=127.0.0.1:6379
set CACHE_TTL_SECONDS=60
go run .\cmd\server
```

#### PowerShell
```powershell
$env:DB_DSN="root:root@tcp(127.0.0.1:3306)/orderdb?parseTime=true"
$env:REDIS_ADDR="127.0.0.1:6379"
$env:CACHE_TTL_SECONDS="60"
go run .\cmd\server
```

Expected logs:
```text
order service=mysql
listening on :8080
```

---

## Manual Test (curl)

> Replace `<id>` with the order id returned by the create call.

### Create
#### Windows CMD
```bat
curl -X POST http://localhost:8080/orders ^
  -H "Content-Type: application/json" ^
  -d "{\"user_id\":\"u1\",\"amount\":100}"
```

### Get (cache miss then hit)
```bat
curl http://localhost:8080/orders/<id>
curl http://localhost:8080/orders/<id>
```

Expected server logs include:
- first GET: `[cache] miss key=order:<id>`
- second GET: `[cache] hit key=order:<id>`

### Cancel
```bat
curl -i -X POST http://localhost:8080/orders/<id>/cancel
```

Repeat cancel (should be conflict):
```bat
curl -i -X POST http://localhost:8080/orders/<id>/cancel
```

Expected:
- first cancel: `200 OK`
- second cancel: `409 Conflict` with `invalid transition`

Cancel non-existent (should be not found):
```bat
curl -i -X POST http://localhost:8080/orders/does-not-exist/cancel
```

Expected:
- `404 Not Found` with `order not found`

---

## Verify Persistence (MySQL)

Check recently created orders:

```bash
docker exec -it order-mysql mysql -uroot -proot -e "USE orderdb; SELECT id,user_id,amount,status,created_at,updated_at FROM orders ORDER BY created_at DESC LIMIT 5;"
```

---

## Verify Cache (Redis)

Inspect cached JSON and TTL:

```bash
docker exec -it order-redis redis-cli GET order:<id>
docker exec -it order-redis redis-cli TTL order:<id>
```

---

## Notes / Design Choices

- **Best-effort cache**: Redis failures should not break core reads/writes; DB remains the source of truth.
- **HTTP semantics**:
  - `404` for missing resources
  - `409` for state conflicts
- **Non-blocking events**: event publishing doesn't impact request latency; drops are logged if buffer is full.

---

## Tech Stack

- Go (`net/http`, `database/sql`)
- MySQL (Docker)
- Redis (Docker)
- Cache-aside + TTL
- Buffered internal event bus
