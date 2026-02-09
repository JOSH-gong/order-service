package model

import "time"

type OrderStatus string

const (
	PENDING   OrderStatus = "PENDING"
	CANCELLED OrderStatus = "CANCELLED"
)

type Order struct {
	ID        string      `json:"id"`
	UserID    string      `json:"user_id"`
	Amount    int64       `json:"amount"`
	Status    OrderStatus `json:"status"`
	CreatedAt time.Time   `json:"created_at"`
	UpdatedAt time.Time   `json:"updated_at"`
}
