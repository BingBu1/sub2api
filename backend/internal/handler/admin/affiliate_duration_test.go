package admin

import (
	"bytes"
	"context"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"testing"
)

type affiliateDurationRepo struct {
	service.AffiliateRepository
	writes int
	days   *int
}

func (r *affiliateDurationRepo) SetUserRebateDurationDays(_ context.Context, _ int64, days *int) error {
	r.writes++
	r.days = days
	return nil
}

func TestAffiliateDurationRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		body           string
		status, writes int
		days           *int
	}{
		{`{"aff_rebate_duration_days":30}`, 200, 1, durationInt(30)},
		{`{"aff_rebate_duration_days":0}`, 200, 1, durationInt(0)},
		{`{"clear_rebate_duration":true}`, 200, 1, nil},
		{`{}`, 200, 0, nil},
		{`{"aff_rebate_duration_days":null}`, 200, 0, nil},
		{`{"aff_rebate_duration_days":-1,"aff_code":"VIP2026"}`, 400, 0, nil},
		{`{"aff_rebate_duration_days":3651}`, 400, 0, nil},
		{`{"aff_rebate_duration_days":1.5}`, 400, 0, nil},
	} {
		t.Run(tc.body, func(t *testing.T) {
			r := &affiliateDurationRepo{}
			h := NewAffiliateHandler(service.NewAffiliateService(r, nil, nil, nil), nil)
			router := gin.New()
			router.PUT("/users/:user_id", h.UpdateUserSettings)
			req := httptest.NewRequest("PUT", "/users/42", bytes.NewBufferString(tc.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			require.Equal(t, tc.status, rec.Code, rec.Body.String())
			require.Equal(t, tc.writes, r.writes)
			require.Equal(t, tc.days, r.days)
		})
	}
}
func durationInt(v int) *int { return &v }
