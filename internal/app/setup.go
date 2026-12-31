package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
)

func (a *App) startSetup(ctx context.Context) error {
	n, err := a.Store.CountUsers(ctx)
	if err != nil {
		return fmt.Errorf("counting users: %w", err)
	}
	if n > 0 {
		a.removeSetupCodeFile()
		return nil
	}
	code, err := a.Auth.BeginSetup()
	if err != nil {
		return fmt.Errorf("creating the setup code: %w", err)
	}
	if err := writeOwnerOnly(a.Cfg.SetupCodePath(), code+"\n"); err != nil {
		slog.Warn("writing the setup code file; the code is in the log", "path", a.Cfg.SetupCodePath(), "err", err)
	}
	return nil
}

func (a *App) EndSetup() {
	a.Auth.EndSetup()
	a.removeSetupCodeFile()
}

func (a *App) removeSetupCodeFile() {
	if err := os.Remove(a.Cfg.SetupCodePath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		slog.Warn("removing the setup code file", "path", a.Cfg.SetupCodePath(), "err", err)
	}
}

func writeOwnerOnly(path, content string) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".setup-code-*.tmp")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_ = tmp.Chmod(0o600)
	if _, err := tmp.WriteString(content); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
