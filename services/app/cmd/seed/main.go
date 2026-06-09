// The seed binary creates the development admin account so a fresh clone
// has an admin principal without hand-editing the database. Idempotent: an
// existing user with the seed email is promoted to admin instead of failing.
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	db "github.com/developernajib/lynk-rest/services/app/internal/gen/db"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/config"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/mysql"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/secure"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "seed:", err)
		os.Exit(1)
	}
}

func run() error {
	if err := config.LoadDotenv(); err != nil {
		return err
	}

	env := config.String("APP_ENV", "development")
	email := config.String("SEED_ADMIN_EMAIL", "admin@example.com")
	password := config.String("SEED_ADMIN_PASSWORD", "")
	name := config.String("SEED_ADMIN_NAME", "Admin")
	writeDSN := config.String("DB_WRITE_DSN", "")
	if writeDSN == "" {
		return fmt.Errorf("DB_WRITE_DSN is required")
	}

	// A generated default password is fine for development; production must
	// state one explicitly.
	defaultPassword := password == ""
	if defaultPassword {
		if env == "production" {
			return fmt.Errorf("SEED_ADMIN_PASSWORD is required in production")
		}
		generated, err := secure.Token(12)
		if err != nil {
			return err
		}
		password = generated
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pools, err := mysql.Connect(ctx, mysql.Config{WriteDSN: writeDSN})
	if err != nil {
		return err
	}
	defer pools.Close()

	queries := db.New(pools.Write)
	now := time.Now()

	// Existing account: promote, never overwrite the password.
	if _, err := queries.GetUserByEmail(ctx, email); err == nil {
		affected, err := queries.SetUserRoleByEmail(ctx, db.SetUserRoleByEmailParams{
			Role:      "admin",
			UpdatedAt: now,
			Email:     email,
		})
		if err != nil {
			return fmt.Errorf("promote %s: %w", email, err)
		}
		fmt.Printf("seed: %s already exists, promoted to admin (%d row)\n", email, affected)
		return nil
	}

	hash, err := secure.HashPassword(password)
	if err != nil {
		return err
	}

	id, err := queries.CreateUser(ctx, db.CreateUserParams{
		Email:        email,
		PasswordHash: hash,
		FullName:     name,
		Role:         "admin",
		Status:       "active",
		Version:      1,
		CreatedAt:    now,
		UpdatedAt:    now,
	})
	if err != nil {
		return fmt.Errorf("create admin: %w", err)
	}

	fmt.Printf("seed: created admin %s (id %d)\n", email, id)
	if defaultPassword {
		// Printed once on creation; never stored in plaintext anywhere.
		fmt.Printf("seed: generated password: %s  (set SEED_ADMIN_PASSWORD to choose your own)\n", password)
	}
	return nil
}
