package service

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	operationOutcomes = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "chargepoint_operation_total",
		Help: "Charge-point operation outcomes by type and result.",
	}, []string{"operation", "result"})

	operationDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "chargepoint_operation_duration_seconds",
		Help:    "Charge-point operation latency in seconds.",
		Buckets: prometheus.DefBuckets,
	}, []string{"operation"})
)
