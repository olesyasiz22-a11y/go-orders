package service_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/service"
)

var ErrDBdown = errors.New("Error from database")

type TestRepository struct {
	DBdown         bool
	CreateOrders   bool
	TestingHistory bool
	items          []order.Order
}

func NewTestRepository() *TestRepository {
	return &TestRepository{
		DBdown:         false,
		CreateOrders:   false,
		TestingHistory: false,
		items:          []order.Order{},
	}
}

func (r *TestRepository) Create(_ context.Context, value order.Order) (order.Order, error) {
	err := error(nil)
	if r.DBdown == true {
		err = ErrDBdown
	}
	return value, err
}

func (r *TestRepository) GetByID(_ context.Context, id int64) (order.Order, error) {
	err := error(nil)
	foundOrder := order.Order{ID: id, Status: order.StatusNew}
	if r.DBdown == true {
		err = ErrDBdown
		foundOrder = order.Order{}
	}
	if id == 0 {
		err = fmt.Errorf("Заказа с ID %v в базе нет: %w", id, order.ErrOrderNotFound)
		foundOrder = order.Order{}
	}

	if r.CreateOrders == true {
		switch id {
		case 2:
			foundOrder = order.Order{ID: id, Status: order.StatusCompleted}
		case 3:
			foundOrder = order.Order{ID: id, Status: order.StatusCancelled}
		case 4:
			foundOrder = order.Order{ID: id, Status: order.StatusProcessing}
		}
	}

	if r.TestingHistory {
		for _, o := range r.items {
			if o.ID == id {
				foundOrder = o
			}
		}
	}

	return foundOrder, err
}

func (r *TestRepository) List(_ context.Context) ([]order.Order, error) {
	err := error(nil)
	ordersList := []order.Order{{}, {}, {}}
	if r.DBdown == true {
		err = ErrDBdown
		ordersList = []order.Order{}
	}
	return ordersList, err
}

func (r *TestRepository) Update(_ context.Context, value order.Order) (order.Order, error) {
	err := error(nil)
	if r.DBdown == true {
		err = ErrDBdown
	}
	return value, err
}

func (r *TestRepository) SetupHistory(id int64) {
	changeTime1 := time.Now()
	changeTime2 := time.Now().Add(time.Minute)
	r.items = []order.Order{{ID: id, History: []order.StatusChange{
		{Status: order.StatusNew, ChangedAt: changeTime1},
		{Status: order.StatusProcessing, ChangedAt: changeTime2},
	}}}
}

func TestCreate(t *testing.T) {
	tests := []struct {
		name      string
		input     order.CreateOrderInput
		DBdown    bool
		wantTotal int64
		wantErr   error
	}{
		{
			name:    "Пустой заказ",
			input:   order.CreateOrderInput{Items: []order.Item{}},
			wantErr: order.ErrInvalidOrder,
		},
		{
			name:    "Пустое имя товара",
			input:   order.CreateOrderInput{Items: []order.Item{{Name: "", Quantity: 3, Price: 1000}}},
			wantErr: order.ErrInvalidOrder,
		},
		{
			name:    "Количество товара = 0",
			input:   order.CreateOrderInput{Items: []order.Item{{Name: "Телефон", Quantity: 0, Price: 1000}}},
			wantErr: order.ErrInvalidOrder,
		},
		{
			name:    "Количество товара отрицательно",
			input:   order.CreateOrderInput{Items: []order.Item{{Name: "Телефон", Quantity: -8, Price: 1000}}},
			wantErr: order.ErrInvalidOrder,
		},
		{
			name:    "Цена товара = 0",
			input:   order.CreateOrderInput{Items: []order.Item{{Name: "Телефон", Quantity: 2, Price: 0}}},
			wantErr: order.ErrInvalidOrder,
		},
		{
			name:    "Цена товара отрицательна",
			input:   order.CreateOrderInput{Items: []order.Item{{Name: "Телефон", Quantity: 2, Price: -100}}},
			wantErr: order.ErrInvalidOrder,
		},
		{
			name: "Проверка подсчета TotalPrice",
			input: order.CreateOrderInput{Items: []order.Item{{Name: "Телефон", Quantity: 1, Price: 1500},
				{Name: "Наушники", Quantity: 2, Price: 500},
				{Name: "Клавиатура", Quantity: 1, Price: 1000}}},
			wantTotal: 3500,
			wantErr:   nil,
		},
		{
			name:      "Корректный заказ",
			input:     order.CreateOrderInput{Items: []order.Item{{Name: "Телефон", Quantity: 1, Price: 1500}}},
			wantTotal: 1500,
			wantErr:   nil,
		},
		{
			name:      "Не удалось сохранить заказ в базу",
			input:     order.CreateOrderInput{Items: []order.Item{{Name: "Телефон", Quantity: 1, Price: 1500}}},
			DBdown:    true,
			wantTotal: 1500,
			wantErr:   ErrDBdown,
		},
	}

	ctx := context.Background()
	testRepo := NewTestRepository()
	testService := service.NewOrderService(testRepo)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testRepo.DBdown = tt.DBdown
			gotOrder, gotErr := testService.Create(ctx, tt.input)
			assert.ErrorIs(t, gotErr, tt.wantErr, "Функция завершилась с неожиданной ошибкой")
			assert.Equal(t, tt.wantTotal, gotOrder.TotalPrice, "Общая цена заказа некорректна")
		})
	}
}

func TestGetByID(t *testing.T) {
	tests := []struct {
		name        string
		id          int64
		DBdown      bool
		wantOrderID int64
		wantErr     error
	}{
		{
			name:        "Некорректный ID",
			id:          0,
			wantOrderID: 0,
			wantErr:     order.ErrOrderNotFound,
		},
		{
			name:        "Корректный ID",
			id:          1,
			wantOrderID: 1,
			wantErr:     nil,
		},
		{
			name:        "Не удалось достать заказ из базы",
			id:          1,
			DBdown:      true,
			wantOrderID: 0,
			wantErr:     ErrDBdown,
		},
	}

	ctx := context.Background()
	testRepo := NewTestRepository()
	testService := service.NewOrderService(testRepo)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testRepo.DBdown = tt.DBdown
			gotOrder, gotErr := testService.GetByID(ctx, tt.id)
			assert.ErrorIs(t, gotErr, tt.wantErr, "Функция завершилась с неожиданной ошибкой")
			assert.Equal(t, tt.wantOrderID, gotOrder.ID, "Извлечен некорректный ID")
		})
	}
}

func TestList(t *testing.T) {
	tests := []struct {
		name           string
		DBdown         bool
		wantOrdersList []order.Order
		wantErr        error
	}{
		{
			name:           "База данных вернула список заказов",
			wantErr:        nil,
			wantOrdersList: []order.Order{{}, {}, {}},
		},
		{
			name:           "База данных упала",
			DBdown:         true,
			wantErr:        ErrDBdown,
			wantOrdersList: []order.Order{},
		},
	}

	ctx := context.Background()
	testRepo := NewTestRepository()
	testService := service.NewOrderService(testRepo)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testRepo.DBdown = tt.DBdown
			gotOrders, gotErr := testService.List(ctx)
			assert.ErrorIs(t, gotErr, tt.wantErr, "Функция завершилась с неожиданной ошибкой")
			assert.Equal(t, tt.wantOrdersList, gotOrders, "Полученный из базы данных список некорректен")
		})
	}
}

func TestUpdateStatus(t *testing.T) {
	tests := []struct {
		name           string
		id             int64
		wantOrderID    int64
		incomingStatus order.Status
		wantStatus     order.Status
		wantErr        error
		DBdown         bool
		CreateOrders   bool
	}{
		{
			name:        "Заказ не существует/некорректный ID",
			id:          0,
			wantOrderID: 0,
			wantErr:     order.ErrOrderNotFound,
		},
		{
			name:           "Невалидный для записи статус",
			id:             1,
			wantOrderID:    1,
			incomingStatus: order.Status("Новый"),
			wantStatus:     order.StatusNew,
			wantErr:        order.ErrInvalidStatus,
		},
		{
			name:           "Статус заказа completed, не может быть изменен",
			id:             2,
			wantOrderID:    2,
			CreateOrders:   true,
			incomingStatus: order.StatusNew,
			wantStatus:     order.StatusCompleted,
			wantErr:        order.ErrInvalidStatusTransition,
		},
		{
			name:           "Статус заказа cancelled, не может быть изменен",
			id:             3,
			wantOrderID:    3,
			CreateOrders:   true,
			incomingStatus: order.StatusNew,
			wantStatus:     order.StatusCancelled,
			wantErr:        order.ErrInvalidStatusTransition,
		},
		{
			name:           "Переход new - new невалиден",
			id:             1,
			wantOrderID:    1,
			incomingStatus: order.StatusNew,
			wantStatus:     order.StatusNew,
			wantErr:        order.ErrInvalidStatusTransition,
		},
		{
			name:           "Переход new - completed невалиден",
			id:             1,
			wantOrderID:    1,
			incomingStatus: order.StatusCompleted,
			wantStatus:     order.StatusNew,
			wantErr:        order.ErrInvalidStatusTransition,
		},
		{
			name:           "Переход processing - new невалиден",
			id:             4,
			wantOrderID:    4,
			CreateOrders:   true,
			incomingStatus: order.StatusNew,
			wantStatus:     order.StatusProcessing,
			wantErr:        order.ErrInvalidStatusTransition,
		},
		{
			name:           "Переход processing - processing невалиден",
			id:             4,
			wantOrderID:    4,
			CreateOrders:   true,
			incomingStatus: order.StatusProcessing,
			wantStatus:     order.StatusProcessing,
			wantErr:        order.ErrInvalidStatusTransition,
		},
		{
			name:           "Корректный переход new - processing",
			id:             1,
			wantOrderID:    1,
			incomingStatus: order.StatusProcessing,
			wantStatus:     order.StatusProcessing,
			wantErr:        nil,
		},
		{
			name:           "Корректный переход new - cancelled",
			id:             1,
			wantOrderID:    1,
			incomingStatus: order.StatusCancelled,
			wantStatus:     order.StatusCancelled,
			wantErr:        nil,
		},
		{
			name:           "Корректный переход processing - completed",
			id:             4,
			wantOrderID:    4,
			CreateOrders:   true,
			incomingStatus: order.StatusCompleted,
			wantStatus:     order.StatusCompleted,
			wantErr:        nil,
		},
		{
			name:           "Корректный переход processing - cancelled",
			id:             4,
			wantOrderID:    4,
			CreateOrders:   true,
			incomingStatus: order.StatusCancelled,
			wantStatus:     order.StatusCancelled,
			wantErr:        nil,
		},
		{
			name:           "База данных упала",
			id:             1,
			wantOrderID:    0,
			DBdown:         true,
			incomingStatus: order.StatusCancelled,
			wantStatus:     "",
			wantErr:        ErrDBdown,
		},
	}

	ctx := context.Background()
	testRepo := NewTestRepository()
	testService := service.NewOrderService(testRepo)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testRepo.DBdown = tt.DBdown
			testRepo.CreateOrders = tt.CreateOrders
			gotOrder, gotErr := testService.UpdateStatus(ctx, tt.id, tt.incomingStatus)
			assert.ErrorIs(t, gotErr, tt.wantErr, "Функция завершилась с неожиданной ошибкой")
			assert.Equal(t, tt.wantOrderID, gotOrder.ID, "Извлечен некорректный ID")
			assert.Equal(t, tt.wantStatus, gotOrder.Status, "Изменение статуса не удалось")
		})
	}
}

func TestHistory(t *testing.T) {

	ctx := context.Background()
	testRepo := NewTestRepository()
	testService := service.NewOrderService(testRepo)

	tests := []struct {
		name           string
		id             int64
		wantErr        error
		TestingHistory bool
		DBdown         bool
		check          func(t *testing.T, orderHistory []order.StatusChange)
	}{
		{
			name:    "Заказ не существует/некорректный ID",
			id:      0,
			wantErr: order.ErrOrderNotFound,
		},
		{
			name:           "Успешное извлечение истории",
			id:             5,
			wantErr:        nil,
			TestingHistory: true,
			check: func(t *testing.T, orderHistory []order.StatusChange) {
				assert.Equal(t, 2, len(orderHistory), "В полученной истории некорректное количество записей")
			},
		},
		{
			name:           "Проверка корректного копирования без возможности влиять на оригинальную историю заказа",
			id:             5,
			wantErr:        nil,
			TestingHistory: true,
			check: func(t *testing.T, orderHistory []order.StatusChange) {
				assert.Equal(t, 2, len(orderHistory), "История заказа пуста")
				orderHistory[0].Status = order.StatusCompleted
				origOrder, _ := testRepo.GetByID(ctx, 5)
				assert.Equal(t, order.StatusNew, origOrder.History[0].Status, "После создания копии была изменена оригинальная история заказа")
			},
		},
		{
			name:           "Проверка хронологического порядка истории",
			id:             5,
			wantErr:        nil,
			TestingHistory: true,
			check: func(t *testing.T, orderHistory []order.StatusChange) {
				for i := 1; i < len(orderHistory); i++ {
					prev := orderHistory[i-1].ChangedAt
					curr := orderHistory[i].ChangedAt
					assert.False(t, curr.Before(prev), "Нарушен хронологический порядок статусов в заказе")
				}
			},
		},
		{
			name:    "База данных упала",
			id:      1,
			DBdown:  true,
			wantErr: ErrDBdown,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testRepo.SetupHistory(tt.id)
			testRepo.DBdown = tt.DBdown
			testRepo.TestingHistory = tt.TestingHistory
			gotHistory, gotErr := testService.History(ctx, tt.id)
			assert.ErrorIs(t, gotErr, tt.wantErr, "Функция завершилась с неожиданной ошибкой")
			if tt.check != nil {
				tt.check(t, gotHistory)
			}
		})
	}
}
