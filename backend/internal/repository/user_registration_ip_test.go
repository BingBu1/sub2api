package repository

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRegistrationQuotaDateAtBeijingMidnight(t *testing.T) {
	midnight := time.Date(2026, 12, 31, 16, 0, 0, 0, time.UTC)
	require.Equal(t, "2026-12-31", registrationQuotaDate(midnight.Add(-time.Nanosecond)))
	require.Equal(t, "2027-01-01", registrationQuotaDate(midnight))
}
