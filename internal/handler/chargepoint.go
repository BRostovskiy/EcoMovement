package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/BRostovskiy/EcoMovement/internal/service"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

var errInvalidJSON = errors.New("invalid JSON body")

type location struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// chargePointParams is transport-only; the handler builds service.ChargePoint
// at the call boundary rather than carrying a domain type in the request.
type chargePointParams struct {
	ExternalID *string  `json:"external_id"`
	Name       string   `json:"name"`
	Location   location `json:"location"`
	Status     string   `json:"status"`
}

func (req *chargePointParams) Decode(r *http.Request) error {
	if err := json.NewDecoder(r.Body).Decode(req); err != nil {
		return errInvalidJSON
	}
	return nil
}

type chargePointResponse struct {
	ID         string    `json:"id"`
	ExternalID *string   `json:"external_id,omitempty"`
	Name       string    `json:"name"`
	Location   location  `json:"location"`
	Status     string    `json:"status"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
	DistanceKm *float64  `json:"distance_km,omitempty"`
}

func toResponse(cp service.ChargePoint, withDistance bool) chargePointResponse {
	resp := chargePointResponse{
		ID:         cp.ID,
		ExternalID: cp.ExternalID,
		Name:       cp.Name,
		Location:   location{Latitude: cp.Location.Latitude, Longitude: cp.Location.Longitude},
		Status:     string(cp.Status),
		CreatedAt:  cp.CreatedAt,
		UpdatedAt:  cp.UpdatedAt,
	}
	if withDistance {
		d := cp.Distance
		resp.DistanceKm = &d
	}
	return resp
}

type getRequest struct {
	id string
}

func (req *getRequest) Decode(r *http.Request) error {
	id := chi.URLParam(r, "id")
	if _, err := uuid.Parse(id); err != nil {
		return err
	}
	req.id = id
	return nil
}

type nearbyRequest struct {
	lat, lon, radius float64
}

func (req *nearbyRequest) Decode(r *http.Request) error {
	q := r.URL.Query()
	lat, err := coord(q, "lat", -90, 90)
	if err != nil {
		return err
	}
	lon, err := coord(q, "lon", -180, 180)
	if err != nil {
		return err
	}
	radius, err := coord(q, "radius", 0, 20040) // half Earth circumference
	if err != nil {
		return err
	}
	if radius <= 0 {
		return errors.New("radius must be greater than 0")
	}
	req.lat, req.lon, req.radius = lat, lon, radius
	return nil
}

func coord(q url.Values, name string, lo, hi float64) (float64, error) {
	raw := q.Get(name)
	if raw == "" {
		return 0, fmt.Errorf("%s is required", name)
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, fmt.Errorf("%s must be a number", name)
	}
	if v < lo || v > hi {
		return 0, fmt.Errorf("%s is out of range", name)
	}
	return v, nil
}

func (h *handler) create(w http.ResponseWriter, r *http.Request) {
	req := chargePointParams{}
	if err := req.Decode(r); err != nil {
		writeError(w, r, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	cp, err := h.svc.Create(r.Context(), service.ChargePoint{
		ExternalID: req.ExternalID,
		Name:       req.Name,
		Location:   service.Location{Latitude: req.Location.Latitude, Longitude: req.Location.Longitude},
		Status:     service.Status(req.Status),
	})
	if err != nil {
		h.respondError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toResponse(cp, false))
}

func (h *handler) get(w http.ResponseWriter, r *http.Request) {
	req := getRequest{}
	if err := req.Decode(r); err != nil {
		writeError(w, r, http.StatusBadRequest, "bad_request", "id is not a valid UUID")
		return
	}

	cp, err := h.svc.Get(r.Context(), req.id)
	if err != nil {
		h.respondError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toResponse(cp, false))
}

func (h *handler) nearby(w http.ResponseWriter, r *http.Request) {
	req := nearbyRequest{}
	if err := req.Decode(r); err != nil {
		writeError(w, r, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	cps, err := h.svc.Nearby(r.Context(), req.lat, req.lon, req.radius)
	if err != nil {
		h.respondError(w, r, err)
		return
	}
	out := make([]chargePointResponse, len(cps))
	for i, cp := range cps {
		out[i] = toResponse(cp, true)
	}
	writeJSON(w, http.StatusOK, out)
}

// respondError maps a service error to a status without leaking internal detail.
// Cancellation writes nothing — the client is gone or chi's Timeout wrote 504.
func (h *handler) respondError(w http.ResponseWriter, r *http.Request, err error) {
	if ve, ok := service.AsValidationError(err); ok {
		writeError(w, r, http.StatusBadRequest, string(ve.Reason), ve.Message)
		return
	}
	switch {
	case errors.Is(err, service.ErrNotFound):
		writeError(w, r, http.StatusNotFound, "not_found", "charge point not found")
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return
	default:
		h.log.Error("service error", "err", err, "path", r.URL.Path)
		writeError(w, r, http.StatusInternalServerError, "internal", "internal error")
	}
}
