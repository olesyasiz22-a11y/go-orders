package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	_ "example.com/order-service/docs"
	"example.com/order-service/internal/order"
	"github.com/go-chi/chi/v5"
	httpSwagger "github.com/swaggo/http-swagger/v2"
)

type OrderService interface {
	Create(ctx context.Context, input order.CreateOrderInput) (order.Order, error)
	GetByID(ctx context.Context, id int64) (order.Order, error)
	List(ctx context.Context) ([]order.Order, error)
	UpdateStatus(ctx context.Context, id int64, status order.Status) (order.Order, error)
	History(ctx context.Context, id int64) ([]order.StatusChange, error)
}

type Handler struct {
	service OrderService
	logger  *slog.Logger
}

func NewRouter(service OrderService, logger *slog.Logger) http.Handler {
	h := &Handler{service: service, logger: logger}
	router := chi.NewRouter()
	router.Use(recoveryMiddleware(logger))
	router.Use(requestLoggingMiddleware(logger))

	router.Get("/swagger/*", httpSwagger.Handler(
		httpSwagger.URL("/swagger/doc.json"),
	))
	router.Get("/health", h.health)
	router.Route("/api/v1/orders", func(r chi.Router) {
		r.Post("/", h.PostNewOrder)
		r.Get("/", h.GetOrderList)
		r.Get("/{id}", h.GetOrderByID)
		r.Patch("/{id}/status", h.UpdateOrderStatus)
		r.Get("/{id}/history", h.GetOrderHistory)
	})

	return router
}

// health отвечает на liveness-пробу.
// @Summary      Проверка жизнеспособности сервиса
// @Description  Возвращает статус сервиса. Используется мониторингом и оркестратором для проверки доступности.
// @ID           health
// @Produce      json
// @Success      200 {object} map[string]string "Сервис работает"
// @Router       /health [get]
func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	h.writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// PostNewOrder создаёт новый заказ.
// @Summary      Создать заказ
// @Description  Принимает JSON с данными заказа и сохраняет его в базе. При некорректных данных от клиента возвращает 400, при ошибке базы - 500.
// @ID           create-order
// @Tags         orders
// @Accept       json
// @Produce      json
// @Param        newOrder body     order.CreateOrderInput true "Данные нового заказа"
// @Success      201  {object} order.Order   "Заказ создан"
// @Failure      400  {object} errorResponse "Некорректный JSON или невалидные данные"
// @Failure      500  {object} errorResponse "Внутренняя ошибка (база данных)"
// @Router       /api/v1/orders [post]
func (h *Handler) PostNewOrder(w http.ResponseWriter, r *http.Request) {
	var clientInput order.CreateOrderInput
	err := json.NewDecoder(r.Body).Decode(&clientInput)
	if err != nil {
		h.writeJSON(w, http.StatusBadRequest, errorResponse{
			Error: "Ошибка во входящем JSON",
			Code:  "INVALID_INPUT",
		})
		return
	}
	ctx := r.Context()
	httpStatus := http.StatusCreated
	createdOrder, err := h.service.Create(ctx, clientInput)
	answer := any(createdOrder)

	if errors.Is(err, order.ErrInvalidOrder) {
		httpStatus = http.StatusBadRequest
		answer = errorResponse{
			Error: "Заказ из входных данных некорректен",
			Code:  "INVALID_INPUT_ORDER",
		}
	} else if err != nil {
		h.logger.Error("Не удалось создать заказ из-за ошибки в базе данных", slog.String("error", err.Error()))
		httpStatus = http.StatusInternalServerError
		answer = errorResponse{
			Error: "База данных завершила работу с ошибкой",
			Code:  "DB_ERROR",
		}
	}
	h.writeJSON(w, httpStatus, answer)
}

// GetOrderList возвращает список всех заказов.
// @Summary      Получить список заказов
// @Description  Возвращает все заказы из базы. Пустая база - не ошибка: вернётся пустой массив, а не 404.
// @ID           list-orders
// @Tags         orders
// @Produce      json
// @Success      200  {array}  order.Order   "Список заказов (может быть пустым)"
// @Failure      500  {object} errorResponse "Внутренняя ошибка (база данных)"
// @Router       /api/v1/orders [get]
func (h *Handler) GetOrderList(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	httpStatus := http.StatusOK
	ordersList, err := h.service.List(ctx)
	answer := any(ordersList)

	if err != nil {
		h.logger.Error("Не удалось извлечь список заказов", slog.String("error", err.Error()))
		httpStatus = http.StatusInternalServerError
		answer = errorResponse{
			Error: "База данных завершила работу с ошибкой",
			Code:  "DB_ERROR",
		}
	}
	h.writeJSON(w, httpStatus, answer)
}

// GetOrderByID возвращает заказ по его идентификатору.
// @Summary      Получить заказ по ID
// @Description  Возвращает один заказ по числовому ID из URL. Если заказ не существует, возвращает 404.
// @ID           get-order-by-id
// @Tags         orders
// @Produce      json
// @Param        id path int true "ID заказа" minimum(1)
// @Success      200  {object} order.Order   "Заказ найден"
// @Failure      404  {object} errorResponse "Заказ с таким ID не найден"
// @Failure      400  {object} errorResponse "ID не является числом"
// @Failure      500  {object} errorResponse "Внутренняя ошибка (база данных)"
// @Router       /api/v1/orders/{id} [get]
func (h *Handler) GetOrderByID(w http.ResponseWriter, r *http.Request) {
	rawID := chi.URLParam(r, "id")
	id, err := strconv.Atoi(rawID)
	if err != nil {
		h.writeJSON(w, http.StatusBadRequest, errorResponse{
			Error: "ID заказа не является числом",
			Code:  "INVALID_ID_TYPE",
		})
		return
	}
	ctx := r.Context()
	orderByID, err := h.service.GetByID(ctx, int64(id))
	answer := any(orderByID)
	httpStatus := http.StatusOK

	if errors.Is(err, order.ErrOrderNotFound) {
		httpStatus = http.StatusNotFound
		answer = errorResponse{
			Error: "Заказ не найден",
			Code:  "ORDER_NOT_FOUND",
		}
	} else if err != nil {
		h.logger.Error("Не удалось получить заказ", slog.String("error", err.Error()))
		httpStatus = http.StatusInternalServerError
		answer = errorResponse{
			Error: "База данных завершила работу с ошибкой",
			Code:  "DB_ERROR",
		}
	}
	h.writeJSON(w, httpStatus, answer)
}

// UpdateOrderStatus обновляет статус существующего заказа.
// @Summary      Обновить статус заказа
// @Description  Принимает новый статус и переводит заказ в него. Переход проверяется строгими правилами: недопустимый переход возвращает 409, недопустимый статус - 400. В ответе возвращается обновлённый заказ.
// @ID           update-order-status
// @Tags         orders
// @Accept       json
// @Produce      json
// @Param        id path int true "ID заказа" minimum(1)
// @Param        newStatus body  order.UpdateStatusInput true "Новый статус заказа"
// @Success      200  {object} order.Order   "Статус обновлён, возвращён актуальный заказ"
// @Failure      404  {object} errorResponse "Заказ с таким ID не найден"
// @Failure      409  {object} errorResponse "Недопустимый переход статуса"
// @Failure      400  {object} errorResponse "Некорректный ID или статус во входящих данных"
// @Failure      500  {object} errorResponse "Внутренняя ошибка (база данных)"
// @Router       /api/v1/orders/{id}/status [patch]
func (h *Handler) UpdateOrderStatus(w http.ResponseWriter, r *http.Request) {
	rawID := chi.URLParam(r, "id")
	id, err := strconv.Atoi(rawID)
	if err != nil {
		h.writeJSON(w, http.StatusBadRequest, errorResponse{
			Error: "ID заказа не является числом",
			Code:  "INVALID_ID_TYPE",
		})
		return
	}
	var clientInput order.UpdateStatusInput
	err = json.NewDecoder(r.Body).Decode(&clientInput)
	if err != nil {
		h.writeJSON(w, http.StatusBadRequest, errorResponse{
			Error: "Ошибка статуса во входящем JSON",
			Code:  "INVALID_INPUT",
		})
		return
	}
	ctx := r.Context()
	updatedOrder, err := h.service.UpdateStatus(ctx, int64(id), clientInput.Status)
	answer := any(updatedOrder)
	httpStatus := http.StatusOK

	if errors.Is(err, order.ErrOrderNotFound) {
		httpStatus = http.StatusNotFound
		answer = errorResponse{
			Error: "Заказ не найден",
			Code:  "ORDER_NOT_FOUND",
		}
	} else if errors.Is(err, order.ErrInvalidStatus) {
		httpStatus = http.StatusBadRequest
		answer = errorResponse{
			Error: "Статус из входных данных некорректен для обновления",
			Code:  "INVALID_INPUT_STATUS",
		}
	} else if errors.Is(err, order.ErrInvalidStatusTransition) {
		httpStatus = http.StatusConflict
		answer = errorResponse{
			Error: "Невозможно обновить старый статус новым - невалидный переход",
			Code:  "INVALID_STATUS_TRANSITION",
		}
	} else if err != nil {
		h.logger.Error("Не удалось обновить статус из-за ошибки в базе данных", slog.String("error", err.Error()))
		httpStatus = http.StatusInternalServerError
		answer = errorResponse{
			Error: "База данных завершила работу с ошибкой",
			Code:  "DB_ERROR",
		}
	}
	h.writeJSON(w, httpStatus, answer)
}

// GetOrderHistory возвращает историю смен статусов заказа.
// @Summary      Получить историю статусов заказа
// @Description  Возвращает список изменений статуса заказа в хронологическом порядке: когда и какой статус был установлен.
// @ID           get-order-history
// @Tags         orders
// @Produce      json
// @Param        id path int true "ID заказа" minimum(1)
// @Success      200  {array}  order.StatusChange "История изменений статуса"
// @Failure      404  {object} errorResponse      "Заказ с таким ID не найден"
// @Failure      400  {object} errorResponse      "ID не является числом"
// @Failure      500  {object} errorResponse      "Внутренняя ошибка (база данных)"
// @Router       /api/v1/orders/{id}/history [get]
func (h *Handler) GetOrderHistory(w http.ResponseWriter, r *http.Request) {
	rawID := chi.URLParam(r, "id")
	id, err := strconv.Atoi(rawID)
	if err != nil {
		h.writeJSON(w, http.StatusBadRequest, errorResponse{
			Error: "ID заказа не является числом",
			Code:  "INVALID_ID_TYPE",
		})
		return
	}
	ctx := r.Context()
	orderHistory, err := h.service.History(ctx, int64(id))
	answer := any(orderHistory)
	httpStatus := http.StatusOK

	if errors.Is(err, order.ErrOrderNotFound) {
		httpStatus = http.StatusNotFound
		answer = errorResponse{
			Error: "Заказ не найден",
			Code:  "ORDER_NOT_FOUND",
		}
	} else if err != nil {
		h.logger.Error("Не удалось получить историю заказа", slog.String("error", err.Error()))
		httpStatus = http.StatusInternalServerError
		answer = errorResponse{
			Error: "База данных завершила работу с ошибкой",
			Code:  "DB_ERROR",
		}
	}
	h.writeJSON(w, httpStatus, answer)
}

type errorResponse struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}

func (h *Handler) writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	err := json.NewEncoder(w).Encode(value)
	if err != nil {
		h.logger.Error("Не удалось вывести корректный JSON", slog.String("error", err.Error()))
	}
}
