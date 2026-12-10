package repository

import (
	"context"
	"database/sql/driver"
	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestAffiliateDurationRepository(t *testing.T) {
	for _, value := range []driver.Value{nil, int64(0), int64(30)} {
		db, m, err := sqlmock.New()
		require.NoError(t, err)
		client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
		repo := &affiliateRepository{client: client}
		columns := []string{"user_id", "aff_code", "aff_code_custom", "aff_rebate_rate_percent", "aff_rebate_duration_days", "inviter_id", "aff_count", "aff_quota", "aff_frozen_quota", "aff_history_quota", "created_at", "updated_at"}
		rows := func() *sqlmock.Rows {
			return sqlmock.NewRows(columns).AddRow(42, "ABCDEF", false, nil, value, nil, 0, 0, 0, 0, time.Now(), time.Now())
		}
		m.ExpectQuery("SELECT user_id,.*aff_rebate_duration_days.*WHERE user_id").WithArgs(int64(42)).WillReturnRows(rows())
		got, err := repo.EnsureUserAffiliate(context.Background(), 42)
		require.NoError(t, err)
		if value == nil {
			require.Nil(t, got.AffRebateDurationDays)
		} else {
			require.Equal(t, int(value.(int64)), *got.AffRebateDurationDays)
		}
		m.ExpectQuery("SELECT user_id,.*aff_rebate_duration_days.*WHERE aff_code").WithArgs("ABCDEF").WillReturnRows(rows())
		byCode, err := repo.GetAffiliateByCode(context.Background(), "abcdef")
		require.NoError(t, err)
		require.Equal(t, got.AffRebateDurationDays, byCode.AffRebateDurationDays)
		m.ExpectBegin()
		m.ExpectQuery("SELECT user_id,.*WHERE user_id").WithArgs(int64(42)).WillReturnRows(rows())
		m.ExpectExec("UPDATE user_affiliates SET aff_rebate_duration_days").WithArgs(value, int64(42)).WillReturnResult(sqlmock.NewResult(0, 1))
		m.ExpectCommit()
		require.NoError(t, repo.SetUserRebateDurationDays(context.Background(), 42, got.AffRebateDurationDays))
		m.ExpectQuery("SELECT COUNT.*OR ua.aff_rebate_duration_days IS NOT NULL").WithArgs("%%").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
		m.ExpectQuery("SELECT ua.user_id,.*ua.aff_rebate_duration_days").WithArgs("%%", 20, 0).WillReturnRows(sqlmock.NewRows([]string{"user_id", "email", "username", "code", "custom", "rate", "duration", "count"}).AddRow(42, "duration@example.com", "Duration", "ABCDEF", false, nil, value, 0))
		list, total, err := repo.ListUsersWithCustomSettings(context.Background(), service.AffiliateAdminFilter{})
		require.NoError(t, err)
		require.Equal(t, int64(1), total)
		require.Len(t, list, 1)
		require.Equal(t, got.AffRebateDurationDays, list[0].AffRebateDurationDays)
		require.NoError(t, m.ExpectationsWereMet())
		_ = db.Close()
	}
}
