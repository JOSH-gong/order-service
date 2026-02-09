package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"time"

	"github.com/aurora/order-service/internal/cache"
	"github.com/aurora/order-service/internal/model"
	_ "github.com/go-sql-driver/mysql"
)

type MySQLOrderService struct {
	db       *sql.DB
	cache    *cache.RedisCache
	cacheTTL time.Duration
	eventBus *orderEventBus
}

func NewMySQLOrderService(dsn, redisAddr string, cacheTTL time.Duration) (*MySQLOrderService, error) {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}

	return &MySQLOrderService{
		db:       db,
		cache:    cache.NewRedisCache(redisAddr),
		cacheTTL: cacheTTL,
		eventBus: newOrderEventBus(100),
	}, nil
}

func (s *MySQLOrderService) CreateOrder(ctx context.Context, userID string, amount int64) (*model.Order, error) {
	now := time.Now().UTC()
	id := newID()

	_, err := s.db.ExecContext(
		ctx,
		"INSERT INTO orders (id, user_id, amount, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)",
		id,
		userID,
		amount,
		model.PENDING,
		now,
		now,
	)
	if err != nil {
		return nil, err
	}

	o := &model.Order{
		ID:        id,
		UserID:    userID,
		Amount:    amount,
		Status:    model.PENDING,
		CreatedAt: now,
		UpdatedAt: now,
	}

	s.invalidateCache(ctx, id)
	s.publishEvent(OrderCreated, id)
	return o, nil
}

func (s *MySQLOrderService) GetOrder(ctx context.Context, id string) (*model.Order, error) {
	cacheKey := orderCacheKey(id)
	cachedOrder, hit, err := s.cache.Get(ctx, cacheKey)
	if err != nil {
		log.Printf("[cache] error get key=%s err=%v", cacheKey, err)
	} else if hit {
		log.Printf("[cache] hit key=%s", cacheKey)
		var o model.Order
		if err := json.Unmarshal(cachedOrder, &o); err == nil {
			return &o, nil
		}
		log.Printf("[cache] error unmarshal key=%s err=%v", cacheKey, err)
	} else {
		log.Printf("[cache] miss key=%s", cacheKey)
	}

	o, err := s.getOrder(ctx, s.db, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrOrderNotFound
	}
	if err != nil {
		return nil, err
	}

	serialized, err := json.Marshal(o)
	if err != nil {
		log.Printf("[cache] error marshal key=%s err=%v", cacheKey, err)
		return o, nil
	}
	if err := s.cache.Set(ctx, cacheKey, serialized, s.cacheTTL); err != nil {
		log.Printf("[cache] error set key=%s err=%v", cacheKey, err)
	}

	return o, nil
}

func (s *MySQLOrderService) CancelOrder(ctx context.Context, id string) (*model.Order, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	now := time.Now().UTC()
	res, err := tx.ExecContext(
		ctx,
		"UPDATE orders SET status = ?, updated_at = ? WHERE id = ? AND status = ?",
		model.CANCELLED,
		now,
		id,
		model.PENDING,
	)
	if err != nil {
		return nil, err
	}

	rows, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}

	if rows == 0 {
		var exists string
		err := tx.QueryRowContext(ctx, "SELECT id FROM orders WHERE id = ?", id).Scan(&exists)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrOrderNotFound
		}
		if err != nil {
			return nil, err
		}
		return nil, ErrInvalidTransition
	}

	o, err := s.getOrder(ctx, tx, id)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	s.invalidateCache(ctx, id)
	s.publishEvent(OrderCancelled, id)
	return o, nil
}

type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func (s *MySQLOrderService) getOrder(ctx context.Context, q queryRower, id string) (*model.Order, error) {
	var (
		o      model.Order
		status string
	)

	err := q.QueryRowContext(
		ctx,
		"SELECT id, user_id, amount, status, created_at, updated_at FROM orders WHERE id = ?",
		id,
	).Scan(&o.ID, &o.UserID, &o.Amount, &status, &o.CreatedAt, &o.UpdatedAt)
	if err != nil {
		return nil, err
	}

	o.Status = model.OrderStatus(status)
	return &o, nil
}

func (s *MySQLOrderService) publishEvent(eventType OrderEventType, orderID string) {
	if s.eventBus == nil {
		return
	}
	s.eventBus.Publish(OrderEvent{
		Type:      eventType,
		OrderID:   orderID,
		Timestamp: time.Now().UTC(),
	})
}

func orderCacheKey(id string) string {
	return "order:" + id
}

func (s *MySQLOrderService) invalidateCache(ctx context.Context, id string) {
	if s.cache == nil {
		return
	}

	key := orderCacheKey(id)
	if err := s.cache.Del(ctx, key); err != nil {
		log.Printf("[cache] error del key=%s err=%v", key, err)
	}
}
