package handler

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/BRostovskiy/EcoMovement/internal/service"
)

// ChargePointService is declared here, on the consumer side, so the handler
// imports only the service package — never a repository.
//
//go:generate go run go.uber.org/mock/mockgen -source=handler.go -destination=mocks/service_mock.go -package=mocks
type ChargePointService interface {
	Create(ctx context.Context, cp service.ChargePoint) (service.ChargePoint, error)
	Get(ctx context.Context, id string) (service.ChargePoint, error)
	Nearby(ctx context.Context, lat, lon, radiusKm float64) ([]service.ChargePoint, error)
}

type handler struct {
	cfg Config
	log *slog.Logger
	svc ChargePointService
}

func New(svc ChargePointService, log *slog.Logger, cfg Config) http.Handler {
	if svc == nil {
		panic("handler: New requires non-nil ChargePointService")
	}
	if log == nil {
		panic("handler: New requires non-nil log")
	}
	return router(&handler{cfg: cfg, log: log, svc: svc})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
