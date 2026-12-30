package users

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// HostPasswordReset is the result of ResetPasswordOnHost.
type HostPasswordReset struct {
	Username string
	Password string
	// Notes tell the operator what can still keep the user from signing in.
	Notes []string
}

// ResetPasswordOnHost sets a random password for a user, signs out all
// sessions and lifts the login lock. Only the command line on the panel host
// calls it, so it does not check permissions.
func ResetPasswordOnHost(ctx context.Context, pool *pgxpool.Pool, rdb *redis.Client, login string, bcryptRounds int) (*HostPasswordReset, error) {
	q := db.New(pool)
	user, err := q.GetUserWithRoleByLogin(ctx, login)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("no user with the name or email %q", login)
	}
	if err != nil {
		return nil, fmt.Errorf("find user: %w", err)
	}

	password := rand.Text()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptRounds)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		// Same lock as a token refresh, so no refresh survives the revoke.
		if _, err := tx.Exec(ctx, refreshUserLockSQL, user.ID); err != nil {
			return err
		}
		txq := q.WithTx(tx)
		if err := txq.UpdateUserPasswordHash(ctx, db.UpdateUserPasswordHashParams{ID: user.ID, PasswordHash: string(hash)}); err != nil {
			return err
		}
		if err := txq.RevokeAllUserTokens(ctx, user.ID); err != nil {
			return err
		}
		return txq.InsertAuditLog(ctx, db.InsertAuditLogParams{
			ID: store.NewID(), UserID: &user.ID, Username: &user.Username,
			Action: "update", Resource: "users", ResourceID: &user.ID,
			Details: []byte(`{"action":"password_reset_on_host"}`),
		})
	})
	if err != nil {
		return nil, fmt.Errorf("save password: %w", err)
	}

	result := &HostPasswordReset{Username: user.Username, Password: password}
	auth.RevokeUserAuth(ctx, rdb, user.ID)
	if err := clearLoginLocks(ctx, rdb, "uid:"+user.ID, user.Username, user.Email); err != nil {
		result.Notes = append(result.Notes, "Redis did not answer. Open pages can stay signed in for some minutes, and a login lock may still be active.")
	}
	if !user.IsActive {
		result.Notes = append(result.Notes, "This user is disabled and can't sign in until an administrator enables it.")
	}
	if user.TwoFactorEnabled {
		result.Notes = append(result.Notes, "Two-factor authentication stays on, so signing in still needs a code or a backup code.")
	}
	return result, nil
}
