package application

import (
	"context"

	"github.com/developernajib/lynk-rest/services/app/internal/modules/identity/domain"
)

// GetProfile loads the authenticated user's profile.
type GetProfile struct {
	users domain.UserRepository
}

// NewGetProfile wires the use case.
func NewGetProfile(users domain.UserRepository) *GetProfile {
	return &GetProfile{users: users}
}

// Execute loads by the principal's id.
func (uc *GetProfile) Execute(ctx context.Context, userID int64) (*domain.User, error) {
	return uc.users.GetByID(ctx, userID)
}
