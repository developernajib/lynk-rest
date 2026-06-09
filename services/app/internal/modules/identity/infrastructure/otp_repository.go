package infrastructure

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	db "github.com/developernajib/lynk-rest/services/app/internal/gen/db"
	"github.com/developernajib/lynk-rest/services/app/internal/modules/identity/domain"
	platformmysql "github.com/developernajib/lynk-rest/services/app/internal/platform/mysql"
)

// OTPRepository persists one-time codes.
type OTPRepository struct {
	pools *platformmysql.Pools
}

// NewOTPRepository builds the repository.
func NewOTPRepository(pools *platformmysql.Pools) *OTPRepository {
	return &OTPRepository{pools: pools}
}

func (r *OTPRepository) querier(ctx context.Context) *db.Queries {
	if tx, ok := platformmysql.TxFromContext(ctx); ok {
		return db.New(tx)
	}
	return db.New(r.pools.Write)
}

// Create records a freshly issued code.
func (r *OTPRepository) Create(ctx context.Context, otp *domain.OTP) error {
	err := r.querier(ctx).CreateOTP(ctx, db.CreateOTPParams{
		UserID:    u64(otp.UserID()),
		Purpose:   string(otp.Purpose()),
		CodeHash:  otp.CodeHash(),
		ExpiresAt: otp.ExpiresAt(),
		CreatedAt: otp.CreatedAt(),
	})
	if err != nil {
		return fmt.Errorf("identity: create otp: %w", err)
	}
	return nil
}

// GetActive returns the newest live code for a user and purpose.
func (r *OTPRepository) GetActive(ctx context.Context, userID int64, purpose domain.OTPPurpose, now time.Time) (*domain.OTP, error) {
	row, err := r.querier(ctx).GetActiveOTP(ctx, db.GetActiveOTPParams{
		UserID:    u64(userID),
		Purpose:   string(purpose),
		ExpiresAt: now,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrInvalidOTP
	}
	if err != nil {
		return nil, fmt.Errorf("identity: get active otp: %w", err)
	}

	var consumedAt *time.Time
	if row.ConsumedAt.Valid {
		consumed := row.ConsumedAt.Time
		consumedAt = &consumed
	}
	return domain.OTPFromState(
		int64(row.ID), int64(row.UserID), domain.OTPPurpose(row.Purpose), //nolint:gosec // ids fit int64
		row.CodeHash, row.ExpiresAt, consumedAt, row.CreatedAt,
	), nil
}

// Consume marks a code used.
func (r *OTPRepository) Consume(ctx context.Context, id int64, now time.Time) error {
	_, err := r.querier(ctx).ConsumeOTP(ctx, db.ConsumeOTPParams{
		ConsumedAt: sql.NullTime{Time: now, Valid: true},
		ID:         u64(id),
	})
	if err != nil {
		return fmt.Errorf("identity: consume otp: %w", err)
	}
	return nil
}
