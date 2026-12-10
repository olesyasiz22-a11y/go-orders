# Go Order Service

Backend-сервис заказов на Go: создание заказов, просмотр списка и карточки,
изменение статуса с контролем допустимых переходов и историей изменений.
Данные хранятся в памяти (in-memory).

## Стек
- Go 1.26.-
- chi - роутинг
- log/slog - структурированные логи (JSON)
- swaggo - Swagger/OpenAPI + Swagger UI

## Запуск
    go mod tidy
    go run ./cmd/api

Сервер: http://localhost:8080, Swagger UI: http://localhost:8080/swagger/index.html

## Эндпоинты
| Метод | Путь | Назначение | Код |
|---|---|---|---:|
| GET | /health | проверка сервиса | 200 |
| POST | /api/v1/orders | создать заказ | 201 |
| GET | /api/v1/orders | вывести список заказов | 200 |
| GET | /api/v1/orders/{id} | достать заказ по ID | 200 |
| PATCH | /api/v1/orders/{id}/status | сменить статус заказа по ID | 200 |
| GET | /api/v1/orders/{id}/history | история статусов заказа по ID | 200 |

## Статусы
new → processing | cancelled; processing → completed | cancelled.
completed и cancelled - конечные.

## Архитектура
    cmd/api/main.go          - точка входа, сборка зависимостей
    internal/order           - предметная модель и ошибки домена
    internal/service         - бизнес-логика (валидация, переходы)
    internal/repository/memory - in-memory хранилище
    internal/handler         - HTTP-слой, middleware, Swagger UI
    docs                     - сгенерированная OpenAPI-документация

## Генерация Swagger
    swag init -g main.go -o docs -d ./cmd/api,./internal/handler --parseDependency --parseInternal

## Тесты
    go test ./...
    go test ./internal/service/... -cover
