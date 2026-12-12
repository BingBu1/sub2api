package admin

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type affiliateManualRepoStub struct {
	service.AffiliateRepository
	calls []service.AffiliateAdminOperation
}

func (r *affiliateManualRepoStub) ApplyAdminAffiliateOperation(_ context.Context, in service.AffiliateAdminOperation) (*service.AffiliateAdminResult, error) {
	r.calls = append(r.calls, in)
	return &service.AffiliateAdminResult{Amount: in.Amount, Replayed: true}, nil
}
func TestAffiliateManualHandlerAuthorization(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, role := range []string{"", service.RoleUser, service.RoleAdmin} {
		t.Run(role, func(t *testing.T) {
			repo := &affiliateManualRepoStub{}
			h := NewAffiliateHandler(service.NewAffiliateService(repo, nil, nil, nil), nil)
			r := gin.New()
			r.Use(func(c *gin.Context) {
				if role != "" {
					c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 7})
					c.Set(string(middleware.ContextKeyUserRole), role)
				}
			})
			r.POST("/rebates", h.AddManualRebate)
			req := httptest.NewRequest("POST", "/rebates", strings.NewReader(`{"inviter_id":1,"invitee_id":2,"amount":5,"note":"manual","actor_id":999}`))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Idempotency-Key", "handler-test")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if role != service.RoleAdmin {
				require.Equal(t, 403, w.Code)
				require.Empty(t, repo.calls)
				return
			}
			require.Equal(t, 200, w.Code)
			require.Len(t, repo.calls, 1)
			require.Equal(t, int64(7), repo.calls[0].ActorID)
			require.Equal(t, "true", w.Header().Get("X-Idempotency-Replayed"))
		})
	}
}
