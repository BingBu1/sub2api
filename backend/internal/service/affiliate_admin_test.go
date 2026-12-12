package service

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type affiliateAdminRepoStub struct {
	AffiliateRepository
	calls []AffiliateAdminOperation
}

func (r *affiliateAdminRepoStub) ApplyAdminAffiliateOperation(_ context.Context, in AffiliateAdminOperation) (*AffiliateAdminResult, error) {
	r.calls = append(r.calls, in)
	return &AffiliateAdminResult{Amount: in.Amount}, nil
}
func TestAffiliateAdminValidationAndIdempotency(t *testing.T) {
	base := AffiliateAdminOperation{Kind: "rebate", InviterID: 1, InviteeID: 2, Amount: 1.23456789, Note: " correction ", ActorID: 3}
	cases := []struct {
		name   string
		change func(*AffiliateAdminOperation)
	}{
		{"no actor", func(in *AffiliateAdminOperation) { in.ActorID = 0 }},
		{"same user", func(in *AffiliateAdminOperation) { in.InviteeID = in.InviterID }},
		{"missing invitee", func(in *AffiliateAdminOperation) { in.InviteeID = 0 }},
		{"negative", func(in *AffiliateAdminOperation) { in.Amount = -1 }},
		{"zero", func(in *AffiliateAdminOperation) { in.Amount = 0 }},
		{"tiny", func(in *AffiliateAdminOperation) { in.Amount = 0.000000001 }},
		{"precision", func(in *AffiliateAdminOperation) { in.Amount = 1.123456789 }},
		{"too large", func(in *AffiliateAdminOperation) { in.Amount = 1000001 }},
		{"nan", func(in *AffiliateAdminOperation) { in.Amount = math.NaN() }},
		{"infinity", func(in *AffiliateAdminOperation) { in.Amount = math.Inf(1) }},
		{"empty note", func(in *AffiliateAdminOperation) { in.Note = "  " }},
		{"long note", func(in *AffiliateAdminOperation) { in.Note = strings.Repeat("字", 501) }},
		{"invalid kind", func(in *AffiliateAdminOperation) { in.Kind = "remove" }},
		{"bind amount", func(in *AffiliateAdminOperation) { in.Kind = "bind" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &affiliateAdminRepoStub{}
			svc := NewAffiliateService(repo, nil, nil, nil)
			in := base
			tc.change(&in)
			_, err := svc.AdminApplyAffiliateOperation(context.Background(), in, "test-key")
			require.Error(t, err)
			require.Empty(t, repo.calls)
		})
	}
	repo := &affiliateAdminRepoStub{}
	svc := NewAffiliateService(repo, nil, nil, nil)
	_, err := svc.AdminApplyAffiliateOperation(context.Background(), base, "")
	require.ErrorIs(t, err, ErrIdempotencyKeyRequired)
	for i := 0; i < 2; i++ {
		_, err = svc.AdminApplyAffiliateOperation(context.Background(), base, "test-key")
		require.NoError(t, err)
	}
	require.Equal(t, repo.calls[0].OperationID, repo.calls[1].OperationID)
	require.Equal(t, "correction", repo.calls[0].Note)
	base.ActorID++
	_, err = svc.AdminApplyAffiliateOperation(context.Background(), base, "test-key")
	require.NoError(t, err)
	require.NotEqual(t, repo.calls[0].OperationID, repo.calls[2].OperationID)
}
