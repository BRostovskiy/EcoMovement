// Package service is the application core: the domain entity, validation, the
// Repo port, and the business operations. It imports neither transport nor
// storage.
package service

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

// Repo is the persistence port. Create is idempotent on ExternalID
// (first-write-wins): a repeat returns the stored row unchanged, never a
// conflict — so the result is invariant to the repeat's payload and existence
// is not observable.
//
//go:generate go run go.uber.org/mock/mockgen -source=service.go -destination=mocks/repo_mock.go -package=mocks
type Repo interface {
	Create(ctx context.Context, cp ChargePoint) (ChargePoint, error)
	GetByID(ctx context.Context, id string) (ChargePoint, error)
	Nearby(ctx context.Context, lat, lon, radiusKm float64) ([]ChargePoint, error)
}

type Service struct {
	repo Repo
	log  *slog.Logger
}

func New(repo Repo, log *slog.Logger) *Service {
	if repo == nil {
		panic("service: New requires non-nil repo")
	}
	if log == nil {
		panic("service: New requires non-nil log")
	}
	return &Service{repo: repo, log: log}
}

func (s *Service) Create(ctx context.Context, cp ChargePoint) (out ChargePoint, err error) {
	defer observe("create", time.Now(), &err)
	if err = Validate(&cp); err != nil {
		return ChargePoint{}, err
	}
	return s.repo.Create(ctx, cp)
}

func (s *Service) Get(ctx context.Context, id string) (cp ChargePoint, err error) {
	defer observe("get", time.Now(), &err)
	return s.repo.GetByID(ctx, id)
}

func (s *Service) Nearby(ctx context.Context, lat, lon, radiusKm float64) (out []ChargePoint, err error) {
	defer observe("nearby", time.Now(), &err)
	return s.repo.Nearby(ctx, lat, lon, radiusKm)
}

func observe(op string, start time.Time, errp *error) {
	operationDuration.WithLabelValues(op).Observe(time.Since(start).Seconds())
	operationOutcomes.WithLabelValues(op, result(*errp)).Inc()
}

func result(err error) string {
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, ErrNotFound):
		return "not_found"
	case isValidation(err):
		return "invalid"
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return "cancelled"
	default:
		return "error"
	}
}

func isValidation(err error) bool {
	_, ok := AsValidationError(err)
	return ok
}
