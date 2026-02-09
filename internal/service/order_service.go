package service

import (
	"context"

	"github.com/aurora/order-service/internal/model"
)

type OrderService interface {
	CreateOrder(ctx context.Context, userID string, amount int64) (*model.Order, error)
	GetOrder(ctx context.Context, id string) (*model.Order, error)
	CancelOrder(ctx context.Context, id string) (*model.Order, error)
}
