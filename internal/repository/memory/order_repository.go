package memory

import (
	"context"
	"fmt"

	"example.com/order-service/internal/order"
)

type OrderRepository struct {
	items  []order.Order
	nextID int64
}

func NewOrderRepository() *OrderRepository {
	return &OrderRepository{
		items:  make([]order.Order, 0),
		nextID: 1,
	}
}

func (r *OrderRepository) Create(_ context.Context, value order.Order) (order.Order, error) {
	value.ID = r.nextID
	r.items = append(r.items, value)
	r.nextID++
	return value, nil
}

func (r *OrderRepository) GetByID(_ context.Context, id int64) (order.Order, error) {
	if id <= 0 || id >= r.nextID {
		err := fmt.Errorf("Заказа с ID %v в базе нет: %w", id, order.ErrOrderNotFound)
		return order.Order{}, err
	}
	return r.items[id-1], nil
}

func (r *OrderRepository) List(_ context.Context) ([]order.Order, error) {
	if len(r.items) == 0 {
		return []order.Order{}, nil
	}
	ordersList := make([]order.Order, len(r.items))
	copy(ordersList, r.items)
	for idx := range ordersList {
		ordersList[idx].Items = make([]order.Item, len(r.items[idx].Items))
		copy(ordersList[idx].Items, r.items[idx].Items)
		ordersList[idx].History = make([]order.StatusChange, len(r.items[idx].History))
		copy(ordersList[idx].History, r.items[idx].History)
	}
	return ordersList, nil
}

func (r *OrderRepository) Update(_ context.Context, value order.Order) (order.Order, error) {
	id := value.ID
	if id <= 0 || id >= r.nextID {
		err := fmt.Errorf("Заказа с ID %v в базе нет: %w", id, order.ErrOrderNotFound)
		return value, err
	}
	r.items[id-1] = value
	return value, nil
}
