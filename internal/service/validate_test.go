package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func extID(s string) *string { return &s }

func TestValidate(t *testing.T) {
	cases := []struct {
		name       string
		in         ChargePoint
		wantReason RejectReason
		wantStatus Status // asserted only on success
		wantName   string // asserted only on success
	}{
		{
			name:       "ok with defaults applied",
			in:         ChargePoint{Name: "  Aldi  ", Location: Location{Latitude: 1, Longitude: 2}},
			wantStatus: StatusAvailable, wantName: "Aldi",
		},
		{
			name:       "ok explicit status",
			in:         ChargePoint{Name: "X", Status: StatusOffline, Location: Location{Latitude: 0, Longitude: 0}},
			wantStatus: StatusOffline, wantName: "X",
		},
		{
			name:       "ok latitude boundary -90",
			in:         ChargePoint{Name: "X", Location: Location{Latitude: -90, Longitude: 0}},
			wantStatus: StatusAvailable, wantName: "X",
		},
		{
			name:       "ok longitude boundary 180",
			in:         ChargePoint{Name: "X", Location: Location{Latitude: 0, Longitude: 180}},
			wantStatus: StatusAvailable, wantName: "X",
		},
		{name: "missing name", in: ChargePoint{Name: "   ", Location: Location{Latitude: 0, Longitude: 0}}, wantReason: ReasonMissingName},
		{name: "invalid status", in: ChargePoint{Name: "X", Status: "available", Location: Location{Latitude: 0, Longitude: 0}}, wantReason: ReasonInvalidStatus},
		{name: "lat above range", in: ChargePoint{Name: "X", Location: Location{Latitude: 90.1, Longitude: 0}}, wantReason: ReasonLatOutOfRange},
		{name: "lat below range", in: ChargePoint{Name: "X", Location: Location{Latitude: -90.1, Longitude: 0}}, wantReason: ReasonLatOutOfRange},
		{name: "lon above range", in: ChargePoint{Name: "X", Location: Location{Latitude: 0, Longitude: 180.1}}, wantReason: ReasonLonOutOfRange},
		{name: "lon below range", in: ChargePoint{Name: "X", Location: Location{Latitude: 0, Longitude: -180.1}}, wantReason: ReasonLonOutOfRange},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cp := c.in
			err := Validate(&cp)
			if c.wantReason != "" {
				ve, ok := AsValidationError(err)
				require.True(t, ok, "want ValidationError, got %v", err)
				assert.Equal(t, c.wantReason, ve.Reason)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, c.wantStatus, cp.Status)
			assert.Equal(t, c.wantName, cp.Name)
		})
	}
}

func TestValidate_NormalisesBlankExternalID(t *testing.T) {
	cp := ChargePoint{Name: "X", ExternalID: extID("   "), Location: Location{Latitude: 0, Longitude: 0}}
	require.NoError(t, Validate(&cp))
	assert.Nil(t, cp.ExternalID, "blank external_id should normalise to nil")

	cp = ChargePoint{Name: "X", ExternalID: extID("  OP-1 "), Location: Location{Latitude: 0, Longitude: 0}}
	require.NoError(t, Validate(&cp))
	require.NotNil(t, cp.ExternalID)
	assert.Equal(t, "OP-1", *cp.ExternalID, "external_id should be trimmed")
}

func TestValidationError_Error(t *testing.T) {
	err := &ValidationError{Reason: ReasonMissingName, Message: "name is required"}
	assert.Equal(t, "missing_name: name is required", err.Error())
}

func TestStatus_Valid(t *testing.T) {
	for _, s := range []Status{StatusAvailable, StatusOccupied, StatusOffline} {
		assert.True(t, s.Valid(), string(s))
	}
	for _, s := range []Status{"", "available", "BROKEN"} {
		assert.False(t, s.Valid(), string(s))
	}
}
