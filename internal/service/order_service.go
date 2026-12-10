package service

import (
	"context"
	"fmt"
	"time"

	"example.com/order-service/internal/order"
)

type OrderService struct {
	repository order.Repository
}

func NewOrderService(repository order.Repository) *OrderService {
	return &OrderService{repository: repository}
}

func (s *OrderService) Create(ctx context.Context, input order.CreateOrderInput) (order.Order, error) {
	var o order.Order
	countOrders := len(input.Items)
	if countOrders == 0 {
		err := fmt.Errorf("Невозможно создать пустой заказ: %w", order.ErrInvalidOrder)
		return o, err
	}
	clientOrder := input.Items
	var totalPrice int64
	for _, item := range clientOrder {
		if item.Name == "" || item.Quantity <= 0 || item.Price <= 0 {
			err := fmt.Errorf("Проверьте поля заказа. Имя не должно быть пустым, а количество и цена должны быть строго больше нуля: %w", order.ErrInvalidOrder)
			return o, err
		}
		totalPrice += item.Price * int64(item.Quantity)

	}
	o.Items = clientOrder
	o.TotalPrice = totalPrice
	o.Status = order.StatusNew
	o.CreatedAt = time.Now()
	o.History = append(o.History, order.StatusChange{Status: o.Status, ChangedAt: o.CreatedAt})
	finalOrder, err := s.repository.Create(ctx, o)
	if err != nil {
		return o, fmt.Errorf("Не удалось сохранить заказ в базу: %w", err)
	}
	return finalOrder, nil
}

func (s *OrderService) GetByID(ctx context.Context, id int64) (order.Order, error) {
	orderByID, err := s.repository.GetByID(ctx, id)
	return orderByID, err
}

func (s *OrderService) List(ctx context.Context) ([]order.Order, error) {
	ordersList, err := s.repository.List(ctx)
	return ordersList, err
}

func (s *OrderService) UpdateStatus(ctx context.Context, id int64, status order.Status) (order.Order, error) {
	orderForUpdate, err := s.GetByID(ctx, id)
	if err != nil {
		return order.Order{}, err
	}

	validStatuses := map[order.Status]bool{order.StatusNew: true,
		order.StatusProcessing: true,
		order.StatusCompleted:  true,
		order.StatusCancelled:  true}

	if !validStatuses[status] {
		return orderForUpdate, fmt.Errorf("Невалидный статус для обновления: %v, ошибка: %w", status, order.ErrInvalidStatus)
	}

	validTransition := false

	switch orderForUpdate.Status {
	case order.StatusNew:
		validTransition = (status == order.StatusProcessing || status == order.StatusCancelled)
	case order.StatusProcessing:
		validTransition = (status == order.StatusCompleted || status == order.StatusCancelled)
	default:
		validTransition = false
	}

	if !validTransition {
		return orderForUpdate, fmt.Errorf("Невалидный переход для статуса: %w", order.ErrInvalidStatusTransition)
	}

	orderForUpdate.Status = status
	changeTime := time.Now()
	orderForUpdate.History = append(orderForUpdate.History, order.StatusChange{Status: orderForUpdate.Status, ChangedAt: changeTime})

	finalOrder, err := s.repository.Update(ctx, orderForUpdate)
	if err != nil {
		return orderForUpdate, fmt.Errorf("Не удалось сохранить обновленный заказ в базу: %w", err)
	}
	return finalOrder, nil
}

func (s *OrderService) History(ctx context.Context, id int64) ([]order.StatusChange, error) {
	relOrder, err := s.repository.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	orderHistory := make([]order.StatusChange, len(relOrder.History))
	copy(orderHistory, relOrder.History)
	return orderHistory, err
}
