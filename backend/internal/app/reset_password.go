package app

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/redisx"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/users"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// runResetPassword gives a user a new random password. It is the way back in
// when the only administrator lost the password, and needs access to the host.
func runResetPassword(args []string, out io.Writer) error {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" || strings.HasPrefix(args[0], "-") {
		return errors.New("usage: aelion-panel reset-password <username or email>")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	st, err := store.Connect(ctx, cfg.Database.URL)
	if err != nil {
		return err
	}
	defer st.Close()
	rdb, err := redisx.Connect(ctx, cfg.Redis.URL)
	if err != nil {
		return err
	}
	defer func() { _ = rdb.Close() }()

	username, password, err := resetPassword(ctx, st.Queries, rdb, strings.TrimSpace(args[0]), cfg.Security.BcryptRounds)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(out, "New password for %s: %s\nAll sessions of this user were signed out.\n", username, password)
	return nil
}

func resetPassword(ctx context.Context, q *db.Queries, rdb *redis.Client, login string, bcryptRounds int) (username, password string, err error) {
	user, err := q.GetUserWithRoleByLogin(ctx, login)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", fmt.Errorf("no user with the name or email %q", login)
	}
	if err != nil {
		return "", "", fmt.Errorf("find user: %w", err)
	}
	password = rand.Text()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptRounds)
	if err != nil {
		return "", "", fmt.Errorf("hash password: %w", err)
	}
	if err := q.UpdateUserPasswordHash(ctx, db.UpdateUserPasswordHashParams{ID: user.ID, PasswordHash: string(hash)}); err != nil {
		return "", "", fmt.Errorf("save password: %w", err)
	}
	if err := q.RevokeAllUserTokens(ctx, user.ID); err != nil {
		return "", "", fmt.Errorf("password changed, but signing out old sessions failed: %w", err)
	}
	auth.RevokeUserAuth(ctx, rdb, user.ID)
	if err := users.ClearLoginLocks(ctx, rdb, user.ID, user.Username, user.Email); err != nil {
		return "", "", fmt.Errorf("password changed, but removing the login lock failed: %w", err)
	}
	return user.Username, password, nil
}
