package domain

import "time"

// Event is a fact the module records for the outside world, published
// through the transactional outbox. Events never carry secrets.
type Event interface {
	// Subject is the bus routing key.
	Subject() string
}

// UserRegistered is published by the register use case after the insert
// assigns the id.
type UserRegistered struct {
	UserID     int64
	Email      string
	FullName   string
	Role       string
	OccurredAt time.Time
}

// Subject implements Event.
func (UserRegistered) Subject() string { return "identity.user.registered" }

// PasswordChanged is raised so security-notification consumers can alert
// the account owner.
type PasswordChanged struct {
	UserID     int64
	OccurredAt time.Time
}

// Subject implements Event.
func (PasswordChanged) Subject() string { return "identity.user.password_changed" }

// RoleChanged is raised when an admin reassigns a user's role.
type RoleChanged struct {
	UserID     int64
	Role       string
	OccurredAt time.Time
}

// Subject implements Event.
func (RoleChanged) Subject() string { return "identity.user.role_changed" }

// PasswordResetRequested is raised when a reset code is issued. It carries
// NO code; delivery goes through the notifier port, never the bus.
type PasswordResetRequested struct {
	UserID     int64
	OccurredAt time.Time
}

// Subject implements Event.
func (PasswordResetRequested) Subject() string { return "identity.user.password_reset_requested" }

// EmailVerified is raised when a user proves their address.
type EmailVerified struct {
	UserID     int64
	OccurredAt time.Time
}

// Subject implements Event.
func (EmailVerified) Subject() string { return "identity.user.email_verified" }

// APIKeyCreated is raised when a machine credential is minted.
type APIKeyCreated struct {
	UserID     int64
	KeyID      int64
	Name       string
	OccurredAt time.Time
}

// Subject implements Event.
func (APIKeyCreated) Subject() string { return "identity.apikey.created" }

// APIKeyRevoked is raised when a machine credential is disabled.
type APIKeyRevoked struct {
	UserID     int64
	KeyID      int64
	OccurredAt time.Time
}

// Subject implements Event.
func (APIKeyRevoked) Subject() string { return "identity.apikey.revoked" }
