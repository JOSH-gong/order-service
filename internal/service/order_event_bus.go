package service

import (
	"log"
	"time"
)

type OrderEventType string

const (
	OrderCreated   OrderEventType = "OrderCreated"
	OrderCancelled OrderEventType = "OrderCancelled"
)

type OrderEvent struct {
	Type      OrderEventType
	OrderID   string
	Timestamp time.Time
}

type orderEventBus struct {
	ch chan OrderEvent
}

func newOrderEventBus(buffer int) *orderEventBus {
	b := &orderEventBus{
		ch: make(chan OrderEvent, buffer),
	}
	go b.run()
	return b
}

func (b *orderEventBus) Publish(e OrderEvent) {
	select {
	case b.ch <- e:
	default:
		log.Printf("[event] drop type=%s order_id=%s reason=buffer_full", e.Type, e.OrderID)
	}
}

func (b *orderEventBus) run() {
	for e := range b.ch {
		log.Printf("[event] type=%s order_id=%s ts=%s", e.Type, e.OrderID, e.Timestamp.Format(time.RFC3339Nano))
	}
}
