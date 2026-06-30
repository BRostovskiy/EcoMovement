package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func router(h *handler) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Heartbeat("/healthz"))
	if h.cfg.RequestTimeout > 0 {
		r.Use(middleware.Timeout(h.cfg.RequestTimeout))
	}
	r.Use(slogAccessLog(h.log))
	r.Use(promMetrics())

	r.Handle("/metrics", promhttp.Handler())

	r.Route("/chargepoints", func(r chi.Router) {
		r.Post("/", h.create)
		r.Get("/nearby", h.nearby) // chi matches the static node ahead of "/{id}"
		r.Get("/{id}", h.get)
	})

	return r
}
