package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

var (
	ErrAffiliateRelationshipInvalid = infraerrors.BadRequest("AFFILIATE_RELATIONSHIP_INVALID", "inviter and invitee must be different users and cannot form an invitation cycle")
	ErrAffiliateManualAmountInvalid = infraerrors.BadRequest("AFFILIATE_MANUAL_AMOUNT_INVALID", "rebate amount must be positive and no greater than 1000000, with at most 8 decimal places")
	ErrAffiliateAdminNoteRequired   = infraerrors.BadRequest("AFFILIATE_ADMIN_NOTE_REQUIRED", "a note of 1 to 500 characters is required")
)

type AffiliateAdminOperation struct {
	Kind        string  `json:"-"`
	InviterID   int64   `json:"inviter_id"`
	InviteeID   int64   `json:"invitee_id"`
	Amount      float64 `json:"amount"`
	Note        string  `json:"note"`
	ActorID     int64   `json:"-"`
	OperationID string  `json:"-"`
}

type AffiliateAdminResult struct {
	InviterID           int64   `json:"inviter_id"`
	InviteeID           int64   `json:"invitee_id"`
	Amount              float64 `json:"amount"`
	LedgerID            *int64  `json:"ledger_id"`
	AvailableQuotaAfter float64 `json:"available_quota_after"`
	HistoryQuotaAfter   float64 `json:"history_quota_after"`
	Replayed            bool    `json:"-"`
}

// Kept separate from the read/automatic accrual contract used by payment services.
type AffiliateAdminMutationRepository interface {
	ApplyAdminAffiliateOperation(context.Context, AffiliateAdminOperation) (*AffiliateAdminResult, error)
}

func (s *AffiliateService) AdminApplyAffiliateOperation(ctx context.Context, input AffiliateAdminOperation, key string) (*AffiliateAdminResult, error) {
	if input.ActorID <= 0 {
		return nil, infraerrors.Forbidden("ADMIN_REQUIRED", "administrator required")
	}
	if input.InviterID <= 0 || input.InviteeID <= 0 || input.InviterID == input.InviteeID {
		return nil, ErrAffiliateRelationshipInvalid
	}
	input.Note = strings.TrimSpace(input.Note)
	if input.Note == "" || utf8.RuneCountInString(input.Note) > 500 {
		return nil, ErrAffiliateAdminNoteRequired
	}
	if input.Kind != "bind" && input.Kind != "rebate" {
		return nil, infraerrors.BadRequest("INVALID_OPERATION", "invalid affiliate operation")
	}
	if input.Kind == "bind" && input.Amount != 0 {
		return nil, ErrAffiliateManualAmountInvalid
	}
	if input.Kind == "rebate" {
		if math.IsNaN(input.Amount) || math.IsInf(input.Amount, 0) || input.Amount <= 0 || input.Amount > 1000000 {
			return nil, ErrAffiliateManualAmountInvalid
		}
		rounded := roundTo(input.Amount, 8)
		if rounded <= 0 || math.Abs(rounded-input.Amount) > 1e-10 {
			return nil, ErrAffiliateManualAmountInvalid
		}
		input.Amount = rounded
	}
	normalized, err := NormalizeIdempotencyKey(key)
	if err != nil {
		return nil, err
	}
	if normalized == "" {
		return nil, ErrIdempotencyKeyRequired
	}
	if s == nil || s.repo == nil {
		return nil, infraerrors.ServiceUnavailable("SERVICE_UNAVAILABLE", "affiliate service unavailable")
	}
	repo, ok := s.repo.(AffiliateAdminMutationRepository)
	if !ok {
		return nil, infraerrors.ServiceUnavailable("SERVICE_UNAVAILABLE", "affiliate admin mutations unavailable")
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("admin.affiliates.%s:%d\x00%s", input.Kind, input.ActorID, normalized)))
	input.OperationID = hex.EncodeToString(sum[:])
	return repo.ApplyAdminAffiliateOperation(ctx, input)
}
