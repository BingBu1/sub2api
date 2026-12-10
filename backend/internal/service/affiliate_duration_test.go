//go:build unit

package service

import (
	"context"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

type durationAffiliateRepo struct {
	AffiliateRepository
	inviter, invitee *AffiliateSummary
	accrued          float64
	duration         *int
	writes           int
}

func (r *durationAffiliateRepo) EnsureUserAffiliate(_ context.Context, id int64) (*AffiliateSummary, error) {
	if id == r.inviter.UserID {
		return r.inviter, nil
	}
	return r.invitee, nil
}
func (r *durationAffiliateRepo) AccrueQuota(_ context.Context, _, _ int64, amount float64, _ int, _ *int64) (bool, error) {
	r.accrued += amount
	return true, nil
}
func (r *durationAffiliateRepo) SetUserRebateDurationDays(_ context.Context, _ int64, days *int) error {
	r.duration = days
	r.writes++
	return nil
}

func TestAffiliateDuration_Accrual(t *testing.T) {
	for _, tc := range []struct {
		name, global string
		custom       *int
		ageDays      int
		want         float64
	}{
		{"inherit-expired", "10", nil, 20, 0},
		{"inherit-active", "30", nil, 20, 20},
		{"custom-longer", "10", intPointerForDuration(30), 20, 20},
		{"custom-shorter", "30", intPointerForDuration(10), 20, 0},
		{"custom-unlimited", "10", intPointerForDuration(0), 4000, 20},
		{"global-unlimited-custom-expired", "0", intPointerForDuration(10), 20, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inviterID := int64(1)
			r := &durationAffiliateRepo{inviter: &AffiliateSummary{UserID: inviterID, AffRebateDurationDays: tc.custom}, invitee: &AffiliateSummary{UserID: 2, InviterID: &inviterID, CreatedAt: time.Now().AddDate(0, 0, -tc.ageDays)}}
			settings := NewSettingService(&settingRepoStub{values: map[string]string{SettingKeyAffiliateEnabled: "true", SettingKeyAffiliateRebateDurationDays: tc.global}}, nil)
			s := NewAffiliateService(r, settings, nil, nil)
			got, err := s.AccrueInviteRebate(context.Background(), 2, 100)
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
			require.Equal(t, tc.want, r.accrued)
		})
	}
}
func intPointerForDuration(v int) *int { return &v }

func TestAffiliateDuration_ValidateAndClear(t *testing.T) {
	r := &durationAffiliateRepo{}
	s := &AffiliateService{repo: r}
	for _, v := range []int{-1, 3651} {
		require.Error(t, s.AdminSetUserRebateDurationDays(context.Background(), 1, &v))
	}
	require.Zero(t, r.writes)
	for _, v := range []int{0, 30, 3650} {
		require.NoError(t, s.AdminSetUserRebateDurationDays(context.Background(), 1, &v))
		require.Equal(t, v, *r.duration)
	}
	require.NoError(t, s.AdminSetUserRebateDurationDays(context.Background(), 1, nil))
	require.Nil(t, r.duration)
}
