package logger_test

import (
	"testing"

	"github.com/BRostovskiy/EcoMovement/internal/logger"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNew(t *testing.T) {
	cases := []struct {
		name   string
		level  string
		format string
	}{
		{"json info", "info", "json"},
		{"text debug", "debug", "text"},
		{"warn level", "warn", "json"},
		{"error level", "error", "text"},
		{"unknown level defaults", "bogus", "json"},
		{"unknown format defaults to json", "info", "bogus"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			log := logger.New(c.level, c.format)
			require.NotNil(t, log)
			assert.NotPanics(t, func() { log.Info("hello", "k", "v") })
		})
	}
}
