package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"

	"rainy/internal/model"
	"rainy/internal/util"
)

const userCols = `id, username, display_name, email, password_enc, is_admin, can_manage, can_download,
	restrict_libraries, api_key_hash, totp_secret_enc, totp_last_step, app_password_enc, created_at, updated_at,
	last_login_at, last_seen_at`

func (s *Store) getUser(ctx context.Context, cond string, arg any) (*model.User, error) {
	var u model.User
	if err := s.db.R.GetContext(ctx, &u, `SELECT `+userCols+` FROM users WHERE `+cond, arg); err != nil {
		return nil, notFound(err)
	}
	if err := s.loadUserLibraries(ctx, &u); err != nil {
		return nil, err
	}
	u.Fill()
	return &u, nil
}

// loadUserLibraries fills LibraryIDs and LibraryFolders of the restricted users among
// users.
func (s *Store) loadUserLibraries(ctx context.Context, users ...*model.User) error {
	byID := map[string]*model.User{}
	for _, u := range users {
		u.LibraryIDs, u.LibraryFolders = []int64{}, []model.LibraryFolder{}
		if u.RestrictLibraries {
			byID[u.ID] = u
		}
	}
	if len(byID) == 0 {
		return nil
	}
	cond, args := "", []any(nil)
	if len(byID) == 1 {
		for id := range byID {
			cond, args = ` WHERE user_id = ?`, []any{id}
		}
	}
	var libs []struct {
		UserID    string `db:"user_id"`
		LibraryID int64  `db:"library_id"`
	}
	if err := s.db.R.SelectContext(ctx, &libs, `SELECT user_id, library_id FROM user_libraries`+cond+
		` ORDER BY user_id, library_id`, args...); err != nil {
		return fmt.Errorf("loading user libraries: %w", err)
	}
	for _, r := range libs {
		if u := byID[r.UserID]; u != nil {
			u.LibraryIDs = append(u.LibraryIDs, r.LibraryID)
		}
	}
	var folders []struct {
		UserID string `db:"user_id"`
		model.LibraryFolder
	}
	if err := s.db.R.SelectContext(ctx, &folders, `SELECT user_id, library_id, path FROM user_folders`+cond+
		` ORDER BY user_id, library_id, path`, args...); err != nil {
		return fmt.Errorf("loading user folders: %w", err)
	}
	for _, r := range folders {
		if u := byID[r.UserID]; u != nil {
			u.LibraryFolders = append(u.LibraryFolders, r.LibraryFolder)
		}
	}
	return nil
}

// saveUserLibraries replaces the granted libraries and folders of u (after
// NormalizeLibraries). Grants on removed libraries are kept even when u leaves them out,
// so they apply again when the library is restored. An unknown library id or an invalid
// folder yields ErrInvalid.
func saveUserLibraries(ctx context.Context, tx *sqlx.Tx, u *model.User) error {
	for _, table := range []string{"user_libraries", "user_folders"} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE user_id = ?
			AND library_id NOT IN (SELECT id FROM libraries WHERE removed_at != 0)`, u.ID); err != nil {
			return err
		}
	}
	known := func(id int64) error {
		var n int
		if err := tx.GetContext(ctx, &n, `SELECT COUNT(*) FROM libraries WHERE id = ?`, id); err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("%w: unknown library %d", ErrInvalid, id)
		}
		return nil
	}
	for _, id := range u.LibraryIDs {
		if err := known(id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO user_libraries (user_id, library_id) VALUES (?, ?)`, u.ID, id); err != nil {
			return err
		}
	}
	for _, f := range u.LibraryFolders {
		if p, ok := model.CleanFolderPath(f.Path); !ok || p != f.Path {
			return fmt.Errorf("%w: invalid folder", ErrInvalid)
		}
		if err := known(f.LibraryID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO user_folders (user_id, library_id, path) VALUES (?, ?, ?)`,
			u.ID, f.LibraryID, f.Path); err != nil {
			return err
		}
	}
	return nil
}

// CreateUser inserts u with its library access. ID (NewID) and timestamps are set when
// empty. A duplicate username (case-insensitive) yields ErrConflict, an unknown granted
// library or an invalid folder ErrInvalid.
func (s *Store) CreateUser(ctx context.Context, u *model.User) error {
	if u.ID == "" {
		u.ID = util.NewID()
	}
	now := util.NowMs()
	if u.CreatedAt == 0 {
		u.CreatedAt = now
	}
	u.UpdatedAt = now
	u.NormalizeLibraries()
	err := s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO users (`+userCols+`)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			u.ID, u.Username, u.DisplayName, u.Email, u.PasswordEnc, u.IsAdmin, u.CanManage, u.CanDownload,
			u.RestrictLibraries, u.APIKeyHash, u.TOTPSecretEnc, u.TOTPLastStep, u.AppPasswordEnc, u.CreatedAt, u.UpdatedAt,
			u.LastLoginAt, u.LastSeenAt); err != nil {
			return constraint(err, "username")
		}
		return saveUserLibraries(ctx, tx, u)
	})
	if err != nil {
		return fmt.Errorf("creating user: %w", err)
	}
	u.Fill()
	return nil
}

// GetUser returns a user by id.
func (s *Store) GetUser(ctx context.Context, id string) (*model.User, error) {
	return s.getUser(ctx, "id = ?", id)
}

// GetUserByUsername returns a user by username (case-insensitive).
func (s *Store) GetUserByUsername(ctx context.Context, username string) (*model.User, error) {
	return s.getUser(ctx, "username = ?", username)
}

// GetUserByAPIKeyHash returns the user owning an API key hash.
func (s *Store) GetUserByAPIKeyHash(ctx context.Context, hash string) (*model.User, error) {
	if hash == "" {
		return nil, ErrNotFound
	}
	return s.getUser(ctx, "api_key_hash = ?", hash)
}

// ListUsers returns all users ordered by username.
func (s *Store) ListUsers(ctx context.Context) ([]model.User, error) {
	users := []model.User{}
	if err := s.db.R.SelectContext(ctx, &users, `SELECT `+userCols+` FROM users ORDER BY username COLLATE NOCASE, id`); err != nil {
		return nil, err
	}
	ptrs := make([]*model.User, len(users))
	for i := range users {
		ptrs[i] = &users[i]
	}
	if err := s.loadUserLibraries(ctx, ptrs...); err != nil {
		return nil, err
	}
	for i := range users {
		users[i].Fill()
	}
	return users, nil
}

// UpdateUser saves username, display name, email, the permission flags and the library
// access of u (not the password, API key or login timestamps). An unknown granted library
// or an invalid folder yields ErrInvalid.
func (s *Store) UpdateUser(ctx context.Context, u *model.User) error {
	u.UpdatedAt = util.NowMs()
	u.NormalizeLibraries()
	err := s.db.Tx(ctx, func(tx *sqlx.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE users SET username = ?, display_name = ?, email = ?,
			is_admin = ?, can_manage = ?, can_download = ?, restrict_libraries = ?, updated_at = ? WHERE id = ?`,
			u.Username, u.DisplayName, u.Email, u.IsAdmin, u.CanManage, u.CanDownload, u.RestrictLibraries, u.UpdatedAt, u.ID)
		if err != nil {
			return constraint(err, "username")
		}
		if err := requireAffected(res, nil); err != nil {
			return err
		}
		return saveUserLibraries(ctx, tx, u)
	})
	if err != nil && !errors.Is(err, ErrNotFound) {
		return fmt.Errorf("updating user: %w", err)
	}
	return err
}

// SetUserProfile saves a user's own display name and email; nil keeps the stored value.
// It writes no other column, so a profile save cannot undo a concurrent change to the
// user's username, roles or library access. ErrNotFound when the user is unknown.
func (s *Store) SetUserProfile(ctx context.Context, id string, displayName, email *string) error {
	return requireAffected(s.db.W.ExecContext(ctx,
		`UPDATE users SET display_name = COALESCE(?, display_name), email = COALESCE(?, email), updated_at = ? WHERE id = ?`,
		displayName, email, util.NowMs(), id))
}

// DeleteUser removes a user (sessions, annotations, playlists, queue and bookmarks cascade).
func (s *Store) DeleteUser(ctx context.Context, id string) error {
	return requireAffected(s.db.W.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id))
}

// CountUsers returns the number of users.
func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := s.db.R.GetContext(ctx, &n, `SELECT COUNT(*) FROM users`)
	return n, err
}

// SetUserPassword stores a new encrypted password and removes the app password, so every
// password reset also revokes the Subsonic credential that stands in for the password.
func (s *Store) SetUserPassword(ctx context.Context, id, passwordEnc string) error {
	return requireAffected(s.db.W.ExecContext(ctx,
		`UPDATE users SET password_enc = ?, app_password_enc = '', updated_at = ? WHERE id = ?`, passwordEnc, util.NowMs(), id))
}

// SetUserAPIKeyHash sets (or clears, with nil) the user's API key hash.
func (s *Store) SetUserAPIKeyHash(ctx context.Context, id string, hash *string) error {
	res, err := s.db.W.ExecContext(ctx, `UPDATE users SET api_key_hash = ?, updated_at = ? WHERE id = ?`, hash, util.NowMs(), id)
	if err != nil {
		return constraint(err, "api key")
	}
	return requireAffected(res, nil)
}

// TouchUserLogin records a successful login (last_login_at and last_seen_at = now).
func (s *Store) TouchUserLogin(ctx context.Context, id string) error {
	now := util.NowMs()
	_, err := s.db.W.ExecContext(ctx, `UPDATE users SET last_login_at = ?, last_seen_at = ? WHERE id = ?`, now, now, id)
	return err
}

// TouchUserSeen sets last_seen_at = now.
func (s *Store) TouchUserSeen(ctx context.Context, id string) error {
	_, err := s.db.W.ExecContext(ctx, `UPDATE users SET last_seen_at = ? WHERE id = ?`, util.NowMs(), id)
	return err
}

// ---- sessions

const sessionCols = `token_hash, user_id, user_agent, ip, created_at, last_seen_at, expires_at`

// CreateSession inserts a session (CreatedAt/LastSeenAt default to now).
func (s *Store) CreateSession(ctx context.Context, sess *model.Session) error {
	now := util.NowMs()
	if sess.CreatedAt == 0 {
		sess.CreatedAt = now
	}
	if sess.LastSeenAt == 0 {
		sess.LastSeenAt = now
	}
	_, err := s.db.W.ExecContext(ctx, `INSERT INTO sessions (`+sessionCols+`) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		sess.TokenHash, sess.UserID, sess.UserAgent, sess.IP, sess.CreatedAt, sess.LastSeenAt, sess.ExpiresAt)
	if err != nil {
		return fmt.Errorf("creating session: %w", constraint(err, "session"))
	}
	return nil
}

// GetSession returns a session by token hash (expired sessions are returned too; the
// caller checks ExpiresAt).
func (s *Store) GetSession(ctx context.Context, tokenHash string) (*model.Session, error) {
	var sess model.Session
	if err := s.db.R.GetContext(ctx, &sess, `SELECT `+sessionCols+` FROM sessions WHERE token_hash = ?`, tokenHash); err != nil {
		return nil, notFound(err)
	}
	return &sess, nil
}

// TouchSession sets last_seen_at = now and a new expiry.
func (s *Store) TouchSession(ctx context.Context, tokenHash string, expiresAt int64) error {
	return s.TouchSessionAt(ctx, tokenHash, util.NowMs(), expiresAt)
}

// TouchSessionAt is TouchSession with an explicit last-seen time.
func (s *Store) TouchSessionAt(ctx context.Context, tokenHash string, seenAt, expiresAt int64) error {
	return requireAffected(s.db.W.ExecContext(ctx,
		`UPDATE sessions SET last_seen_at = ?, expires_at = ? WHERE token_hash = ?`, seenAt, expiresAt, tokenHash))
}

// DeleteSession removes a session (no error if it does not exist).
func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := s.db.W.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
	return err
}

// DeleteUserSessions removes every session of a user.
func (s *Store) DeleteUserSessions(ctx context.Context, userID string) error {
	_, err := s.db.W.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID)
	return err
}

// DeleteOtherUserSessions removes every session of a user except the one matching keepTokenHash.
func (s *Store) DeleteOtherUserSessions(ctx context.Context, userID, keepTokenHash string) error {
	if keepTokenHash == "" {
		return s.DeleteUserSessions(ctx, userID)
	}
	_, err := s.db.W.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND token_hash != ?`, userID, keepTokenHash)
	return err
}

// PurgeExpiredSessions deletes sessions whose expiry has passed.
func (s *Store) PurgeExpiredSessions(ctx context.Context) error {
	_, err := s.db.W.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at < ?`, util.NowMs())
	return err
}

// ---- two-factor sign-in

// EnableUserTwoFactor turns two-factor sign-in on with an encrypted secret and app
// password and the step of the code that confirmed it. It reports false and changes
// nothing when the user is unknown or already has it on, so of two concurrent setups only
// one wins.
func (s *Store) EnableUserTwoFactor(ctx context.Context, id, secretEnc string, step int64, appPasswordEnc string) (bool, error) {
	if secretEnc == "" {
		return false, errors.New("turning two-factor sign-in on needs a secret")
	}
	res, err := s.db.W.ExecContext(ctx,
		`UPDATE users SET totp_secret_enc = ?, totp_last_step = ?, app_password_enc = ?, updated_at = ?
		 WHERE totp_secret_enc = '' AND id = ?`,
		secretEnc, step, appPasswordEnc, util.NowMs(), id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// ClearUserTwoFactor turns two-factor sign-in off and removes the app password.
func (s *Store) ClearUserTwoFactor(ctx context.Context, id string) error {
	return requireAffected(s.db.W.ExecContext(ctx,
		`UPDATE users SET totp_secret_enc = '', totp_last_step = 0, app_password_enc = '', updated_at = ? WHERE id = ?`,
		util.NowMs(), id))
}

// SpendTOTPStep records that a code of step was accepted for the user. It reports false
// when a code of that step or a later one was accepted already, so each code works once.
func (s *Store) SpendTOTPStep(ctx context.Context, id string, step int64) (bool, error) {
	res, err := s.db.W.ExecContext(ctx,
		`UPDATE users SET totp_last_step = ? WHERE id = ? AND totp_secret_enc != '' AND totp_last_step < ?`, step, id, step)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// SetUserAppPassword replaces the encrypted app password of a user whose two-factor
// sign-in is on ("" removes it). ErrNotFound when the user is unknown or has it off.
func (s *Store) SetUserAppPassword(ctx context.Context, id, appPasswordEnc string) error {
	return requireAffected(s.db.W.ExecContext(ctx,
		`UPDATE users SET app_password_enc = ?, updated_at = ? WHERE id = ? AND totp_secret_enc != ''`,
		appPasswordEnc, util.NowMs(), id))
}
