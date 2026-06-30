package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/BRostovskiy/EcoMovement/internal/handler"
	"github.com/BRostovskiy/EcoMovement/internal/handler/mocks"
	"github.com/BRostovskiy/EcoMovement/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

const sampleID = "11111111-1111-1111-1111-111111111111"

func newTestHandler(t *testing.T) (http.Handler, *mocks.MockChargePointService) {
	t.Helper()
	svc := mocks.NewMockChargePointService(gomock.NewController(t))
	h := handler.New(svc, slog.New(slog.NewTextHandler(io.Discard, nil)), handler.Config{})
	return h, svc
}

func do(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	rr := httptest.NewRecorder()
	var r *http.Request
	if body != "" {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	h.ServeHTTP(rr, r)
	return rr
}

func decode(t *testing.T, rr *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &m))
	return m
}

func TestRoutes(t *testing.T) {
	okCP := service.ChargePoint{
		ID: sampleID, Name: "Aldi", Status: service.StatusAvailable,
		Location: service.Location{Latitude: 52.5, Longitude: 13.4},
	}

	cases := []struct {
		name     string
		method   string
		path     string
		body     string
		setup    func(m *mocks.MockChargePointService)
		wantCode int
		verify   func(t *testing.T, rr *httptest.ResponseRecorder)
	}{
		{
			name: "create ok returns 201", method: http.MethodPost, path: "/chargepoints",
			body:     `{"name":"Aldi","location":{"latitude":52.5,"longitude":13.4}}`,
			setup:    func(m *mocks.MockChargePointService) { m.EXPECT().Create(gomock.Any(), gomock.Any()).Return(okCP, nil) },
			wantCode: http.StatusCreated,
			verify: func(t *testing.T, rr *httptest.ResponseRecorder) {
				assert.Contains(t, rr.Header().Get("Content-Type"), "application/json")
				m := decode(t, rr)
				assert.Equal(t, sampleID, m["id"])
				assert.Equal(t, "AVAILABLE", m["status"])
				assert.Equal(t, 52.5, m["location"].(map[string]any)["latitude"])
			},
		},
		{
			name: "create invalid json returns 400", method: http.MethodPost, path: "/chargepoints",
			body: `{not json`, wantCode: http.StatusBadRequest,
			verify: func(t *testing.T, rr *httptest.ResponseRecorder) {
				assert.Equal(t, "bad_request", decode(t, rr)["code"])
			},
		},
		{
			name: "create validation error maps reason to 400", method: http.MethodPost, path: "/chargepoints",
			body: `{"name":""}`,
			setup: func(m *mocks.MockChargePointService) {
				m.EXPECT().Create(gomock.Any(), gomock.Any()).
					Return(service.ChargePoint{}, &service.ValidationError{Reason: service.ReasonMissingName, Message: "name is required"})
			},
			wantCode: http.StatusBadRequest,
			verify: func(t *testing.T, rr *httptest.ResponseRecorder) {
				m := decode(t, rr)
				assert.Equal(t, "missing_name", m["code"])
				assert.Equal(t, "name is required", m["message"])
			},
		},
		{
			name: "create internal error does not leak detail", method: http.MethodPost, path: "/chargepoints",
			body: `{"name":"X","location":{"latitude":1,"longitude":2}}`,
			setup: func(m *mocks.MockChargePointService) {
				m.EXPECT().Create(gomock.Any(), gomock.Any()).Return(service.ChargePoint{}, errors.New("kaboom secret dsn"))
			},
			wantCode: http.StatusInternalServerError,
			verify: func(t *testing.T, rr *httptest.ResponseRecorder) {
				m := decode(t, rr)
				assert.Equal(t, "internal", m["code"])
				assert.NotContains(t, m["message"], "kaboom")
				assert.NotContains(t, m["message"], "secret")
			},
		},
		{
			name: "get ok returns 200", method: http.MethodGet, path: "/chargepoints/" + sampleID,
			setup:    func(m *mocks.MockChargePointService) { m.EXPECT().Get(gomock.Any(), sampleID).Return(okCP, nil) },
			wantCode: http.StatusOK,
			verify: func(t *testing.T, rr *httptest.ResponseRecorder) {
				assert.Equal(t, sampleID, decode(t, rr)["id"])
			},
		},
		{
			name: "get bad uuid returns 400", method: http.MethodGet, path: "/chargepoints/not-a-uuid",
			wantCode: http.StatusBadRequest,
			verify: func(t *testing.T, rr *httptest.ResponseRecorder) {
				assert.Equal(t, "bad_request", decode(t, rr)["code"])
			},
		},
		{
			name: "get not found returns 404", method: http.MethodGet, path: "/chargepoints/" + sampleID,
			setup: func(m *mocks.MockChargePointService) {
				m.EXPECT().Get(gomock.Any(), sampleID).Return(service.ChargePoint{}, service.ErrNotFound)
			},
			wantCode: http.StatusNotFound,
			verify: func(t *testing.T, rr *httptest.ResponseRecorder) {
				m := decode(t, rr)
				assert.Equal(t, "not_found", m["code"])
				assert.NotEmpty(t, m["request_id"])
			},
		},
		{
			name: "nearby ok returns array with distance", method: http.MethodGet,
			path: "/chargepoints/nearby?lat=52.5&lon=13.4&radius=5",
			setup: func(m *mocks.MockChargePointService) {
				m.EXPECT().Nearby(gomock.Any(), 52.5, 13.4, 5.0).Return([]service.ChargePoint{{ID: sampleID, Distance: 1.23}}, nil)
			},
			wantCode: http.StatusOK,
			verify: func(t *testing.T, rr *httptest.ResponseRecorder) {
				var arr []map[string]any
				require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &arr))
				require.Len(t, arr, 1)
				assert.Equal(t, sampleID, arr[0]["id"])
				assert.Equal(t, 1.23, arr[0]["distance_km"])
			},
		},
		{
			name: "nearby empty result is empty array not null", method: http.MethodGet,
			path:     "/chargepoints/nearby?lat=0&lon=0&radius=1",
			setup:    func(m *mocks.MockChargePointService) { m.EXPECT().Nearby(gomock.Any(), 0.0, 0.0, 1.0).Return(nil, nil) },
			wantCode: http.StatusOK,
			verify: func(t *testing.T, rr *httptest.ResponseRecorder) {
				assert.Equal(t, "[]", strings.TrimSpace(rr.Body.String()))
			},
		},
		{
			name: "nearby missing radius returns 400", method: http.MethodGet,
			path: "/chargepoints/nearby?lat=1&lon=2", wantCode: http.StatusBadRequest,
		},
		{
			name: "nearby non-numeric lat returns 400", method: http.MethodGet,
			path: "/chargepoints/nearby?lat=abc&lon=2&radius=5", wantCode: http.StatusBadRequest,
		},
		{
			name: "nearby lat out of range returns 400", method: http.MethodGet,
			path: "/chargepoints/nearby?lat=200&lon=2&radius=5", wantCode: http.StatusBadRequest,
		},
		{
			name: "nearby zero radius returns 400", method: http.MethodGet,
			path: "/chargepoints/nearby?lat=1&lon=2&radius=0", wantCode: http.StatusBadRequest,
		},
		{name: "healthz returns 200", method: http.MethodGet, path: "/healthz", wantCode: http.StatusOK},
		{
			name: "metrics exposes prometheus", method: http.MethodGet, path: "/metrics", wantCode: http.StatusOK,
			verify: func(t *testing.T, rr *httptest.ResponseRecorder) {
				assert.Contains(t, rr.Body.String(), "# HELP")
			},
		},
		{name: "unknown route returns 404", method: http.MethodGet, path: "/v1/nope", wantCode: http.StatusNotFound},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h, svc := newTestHandler(t)
			if c.setup != nil {
				c.setup(svc)
			}
			rr := do(h, c.method, c.path, c.body)
			assert.Equal(t, c.wantCode, rr.Code)
			if c.verify != nil {
				c.verify(t, rr)
			}
		})
	}
}

// TestNearbyBeatsIDRoute proves chi matches the static /nearby node ahead of
// the /{id} param node: the request reaches nearby (200 array), not get.
func TestNearbyBeatsIDRoute(t *testing.T) {
	h, svc := newTestHandler(t)
	svc.EXPECT().Nearby(gomock.Any(), 1.0, 2.0, 5.0).Return([]service.ChargePoint{}, nil)
	rr := do(h, http.MethodGet, "/chargepoints/nearby?lat=1&lon=2&radius=5", "")
	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, "[]", strings.TrimSpace(rr.Body.String()))
}

func TestContextCancelled_NoBody(t *testing.T) {
	for _, e := range []error{context.Canceled, context.DeadlineExceeded} {
		t.Run(e.Error(), func(t *testing.T) {
			h, svc := newTestHandler(t)
			svc.EXPECT().Get(gomock.Any(), sampleID).Return(service.ChargePoint{}, e)
			rr := do(h, http.MethodGet, "/chargepoints/"+sampleID, "")
			assert.Equal(t, http.StatusOK, rr.Code)
			assert.Empty(t, rr.Body.String())
		})
	}
}

func TestRequestTimeout_Yields504(t *testing.T) {
	svc := mocks.NewMockChargePointService(gomock.NewController(t))
	svc.EXPECT().Get(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, _ string) (service.ChargePoint, error) {
			select {
			case <-time.After(200 * time.Millisecond):
				return service.ChargePoint{ID: sampleID}, nil
			case <-ctx.Done():
				return service.ChargePoint{}, ctx.Err()
			}
		})
	h := handler.New(svc, slog.New(slog.NewTextHandler(io.Discard, nil)),
		handler.Config{RequestTimeout: 10 * time.Millisecond})

	rr := do(h, http.MethodGet, "/chargepoints/"+sampleID, "")
	assert.Equal(t, http.StatusGatewayTimeout, rr.Code)
}

func TestNew_PanicsOnNil(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := mocks.NewMockChargePointService(gomock.NewController(t))
	cases := []struct {
		name string
		svc  handler.ChargePointService
		log  *slog.Logger
	}{
		{"nil svc", nil, log},
		{"nil log", svc, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Panics(t, func() { handler.New(c.svc, c.log, handler.Config{}) })
		})
	}
}
