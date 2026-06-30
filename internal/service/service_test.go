package service_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/BRostovskiy/EcoMovement/internal/service"
	"github.com/BRostovskiy/EcoMovement/internal/service/mocks"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func extID(s string) *string { return &s }

func newSvc(t *testing.T) (*service.Service, *mocks.MockRepo) {
	t.Helper()
	repo := mocks.NewMockRepo(gomock.NewController(t))
	return service.New(repo, slog.New(slog.NewTextHandler(io.Discard, nil))), repo
}

func TestCreate_ValidatesBeforePersisting(t *testing.T) {
	svc, repo := newSvc(t)
	// No repo.EXPECT(): gomock fails if Create is called on invalid input.
	_ = repo
	_, err := svc.Create(context.Background(), service.ChargePoint{Name: "  "})
	ve, ok := service.AsValidationError(err)
	require.True(t, ok, "want ValidationError, got %v", err)
	assert.Equal(t, service.ReasonMissingName, ve.Reason)
}

func TestCreate_NormalisesAndPersists(t *testing.T) {
	svc, repo := newSvc(t)
	// The normalised entity (trimmed name, defaulted status) must reach the repo.
	want := service.ChargePoint{Name: "Aldi", Status: service.StatusAvailable, Location: service.Location{Latitude: 1, Longitude: 2}}
	repo.EXPECT().Create(gomock.Any(), want).Return(service.ChargePoint{ID: "id-1"}, nil)

	out, err := svc.Create(context.Background(),
		service.ChargePoint{Name: "  Aldi  ", Location: service.Location{Latitude: 1, Longitude: 2}})
	require.NoError(t, err)
	assert.Equal(t, "id-1", out.ID)
}

// Create is idempotent on external_id: the adapter returns the stored row; the
// service passes it through unchanged.
func TestCreate_ReturnsStoredRow(t *testing.T) {
	svc, repo := newSvc(t)
	stored := service.ChargePoint{ID: "id-1", Name: "Aldi", ExternalID: extID("OP-1"),
		Location: service.Location{Latitude: 1, Longitude: 2}, Status: service.StatusAvailable}
	repo.EXPECT().Create(gomock.Any(), gomock.Any()).Return(stored, nil)

	out, err := svc.Create(context.Background(),
		service.ChargePoint{Name: "Aldi", ExternalID: extID("OP-1"), Location: service.Location{Latitude: 1, Longitude: 2}})
	require.NoError(t, err)
	assert.Equal(t, stored, out)
}

func TestGet_Propagation(t *testing.T) {
	want := service.ChargePoint{ID: "id-1", Name: "X"}
	cases := []struct {
		name      string
		out       service.ChargePoint
		err       error
		wantErrIs error
	}{
		{name: "found", out: want},
		{name: "not found", err: service.ErrNotFound, wantErrIs: service.ErrNotFound},
		{name: "arbitrary", err: errors.New("db down")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			svc, repo := newSvc(t)
			repo.EXPECT().GetByID(gomock.Any(), "id-1").Return(c.out, c.err)

			got, err := svc.Get(context.Background(), "id-1")
			if c.err != nil {
				assert.Error(t, err)
				if c.wantErrIs != nil {
					assert.ErrorIs(t, err, c.wantErrIs)
				}
				return
			}
			require.NoError(t, err)
			assert.Equal(t, want, got)
		})
	}
}

func TestNearby_Propagation(t *testing.T) {
	svc, repo := newSvc(t)
	want := []service.ChargePoint{{ID: "a"}, {ID: "b"}}
	repo.EXPECT().Nearby(gomock.Any(), 1.0, 2.0, 3.0).Return(want, nil)
	got, err := svc.Nearby(context.Background(), 1, 2, 3)
	require.NoError(t, err)
	assert.Equal(t, want, got)

	svc2, repo2 := newSvc(t)
	repo2.EXPECT().Nearby(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, errors.New("boom"))
	_, err = svc2.Nearby(context.Background(), 1, 2, 3)
	assert.Error(t, err)
}

func TestNew_PanicsOnNil(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	repo := mocks.NewMockRepo(gomock.NewController(t))
	cases := []struct {
		name string
		repo service.Repo
		log  *slog.Logger
	}{
		{"nil repo", nil, log},
		{"nil log", repo, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Panics(t, func() { service.New(c.repo, c.log) })
		})
	}
}

func TestOperationMetrics(t *testing.T) {
	cases := []struct {
		name   string
		expect func(*mocks.MockRepo)
		run    func(*service.Service)
		op     string
		result string
	}{
		{
			name: "create ok",
			expect: func(m *mocks.MockRepo) {
				m.EXPECT().Create(gomock.Any(), gomock.Any()).Return(service.ChargePoint{}, nil)
			},
			run: func(s *service.Service) {
				_, _ = s.Create(context.Background(), service.ChargePoint{Name: "X", Location: service.Location{Latitude: 1, Longitude: 2}})
			},
			op: "create", result: "ok",
		},
		{
			name:   "create invalid (repo not called)",
			expect: func(m *mocks.MockRepo) {},
			run:    func(s *service.Service) { _, _ = s.Create(context.Background(), service.ChargePoint{Name: ""}) },
			op:     "create", result: "invalid",
		},
		{
			name: "get not_found",
			expect: func(m *mocks.MockRepo) {
				m.EXPECT().GetByID(gomock.Any(), gomock.Any()).Return(service.ChargePoint{}, service.ErrNotFound)
			},
			run: func(s *service.Service) { _, _ = s.Get(context.Background(), "x") },
			op:  "get", result: "not_found",
		},
		{
			name: "nearby error",
			expect: func(m *mocks.MockRepo) {
				m.EXPECT().Nearby(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, errors.New("boom"))
			},
			run: func(s *service.Service) { _, _ = s.Nearby(context.Background(), 1, 2, 3) },
			op:  "nearby", result: "error",
		},
		{
			name: "get cancelled",
			expect: func(m *mocks.MockRepo) {
				m.EXPECT().GetByID(gomock.Any(), gomock.Any()).Return(service.ChargePoint{}, context.Canceled)
			},
			run: func(s *service.Service) { _, _ = s.Get(context.Background(), "x") },
			op:  "get", result: "cancelled",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			svc, repo := newSvc(t)
			c.expect(repo)
			before := counterValue(t, c.op, c.result)
			c.run(svc)
			assert.Equal(t, before+1, counterValue(t, c.op, c.result), "op=%s result=%s", c.op, c.result)
		})
	}
}

// counterValue reads chargepoint_operation_total{operation,result} from the
// default gatherer (the metric is registered package-private, so an external
// test reads it via the exposition path rather than the collector handle).
func counterValue(t *testing.T, op, result string) float64 {
	t.Helper()
	mfs, err := prometheus.DefaultGatherer.Gather()
	require.NoError(t, err)
	for _, mf := range mfs {
		if mf.GetName() != "chargepoint_operation_total" {
			continue
		}
		for _, m := range mf.GetMetric() {
			labels := map[string]string{}
			for _, lp := range m.GetLabel() {
				labels[lp.GetName()] = lp.GetValue()
			}
			if labels["operation"] == op && labels["result"] == result {
				return m.GetCounter().GetValue()
			}
		}
	}
	return 0
}
