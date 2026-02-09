package service

import (
	"context"
	"sync"
	"time"

	"github.com/aurora/order-service/internal/model"
)

type MemoryOrderService struct {
	mu       sync.RWMutex
	orders   map[string]*model.Order
	eventBus *orderEventBus
}

func NewMemoryOrderService() *MemoryOrderService {
	return &MemoryOrderService{
		orders:   make(map[string]*model.Order),
		eventBus: newOrderEventBus(100),
	}
}

func (s *MemoryOrderService) CreateOrder(ctx context.Context, userID string, amount int64) (*model.Order, error) {
	now := time.Now().UTC()
	id := newID()

	o := &model.Order{
		ID:        id,
		UserID:    userID,
		Amount:    amount,
		Status:    model.PENDING,
		CreatedAt: now,
		UpdatedAt: now,
	}

	s.mu.Lock()
	s.orders[id] = o
	s.mu.Unlock()

	s.publishEvent(OrderCreated, id)
	return clone(o), nil
}

func (s *MemoryOrderService) GetOrder(ctx context.Context, id string) (*model.Order, error) {
	s.mu.RLock()
	o, ok := s.orders[id]
	s.mu.RUnlock()
	if !ok {
		return nil, ErrOrderNotFound
	}
	return clone(o), nil
}

func (s *MemoryOrderService) CancelOrder(ctx context.Context, id string) (*model.Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	o, ok := s.orders[id]
	if !ok {
		return nil, ErrOrderNotFound
	}
	if o.Status == model.CANCELLED {
		return nil, ErrInvalidTransition
	}

	o.Status = model.CANCELLED
	o.UpdatedAt = time.Now().UTC()

	s.publishEvent(OrderCancelled, id)
	return clone(o), nil
}

func clone(o *model.Order) *model.Order {
	c := *o
	return &c
}

func (s *MemoryOrderService) publishEvent(eventType OrderEventType, orderID string) {
	if s.eventBus == nil {
		return
	}
	s.eventBus.Publish(OrderEvent{
		Type:      eventType,
		OrderID:   orderID,
		Timestamp: time.Now().UTC(),
	})
}
