package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/appdir"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/redisx"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/users"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
)

const systemEnvFile = "/etc/aelion/panel.env"

// runResetPassword gives a user a new random password. It is the way back in
// when the only administrator lost the password, and needs access to the host.
func runResetPassword(args []string, out io.Writer) error {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" || strings.HasPrefix(args[0], "-") {
		return errors.New("usage: aelion-panel reset-password <username or email>")
	}
	if f, err := os.Open(systemEnvFile); err == nil {
		_ = f.Close()
	} else if errors.Is(err, os.ErrPermission) {
		return fmt.Errorf("can't read %s, run this command with sudo", systemEnvFile)
	}
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("%w (settings from %s)", err, appdir.EnvFile())
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	st, err := store.Connect(ctx, cfg.Database.URL)
	if err != nil {
		return fmt.Errorf("%w (settings from %s)", err, appdir.EnvFile())
	}
	defer st.Close()
	rdb, err := redisx.Connect(ctx, cfg.Redis.URL)
	if err != nil {
		return err
	}
	defer func() { _ = rdb.Close() }()

	reset, err := users.ResetPasswordOnHost(ctx, st.Pool, rdb, strings.TrimSpace(args[0]), cfg.Security.BcryptRounds)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(out, "New password for %s: %s\nOld sessions of this user were signed out.\n", reset.Username, reset.Password)
	for _, note := range reset.Notes {
		_, _ = fmt.Fprintln(out, "Note: "+note)
	}
	return nil
}
