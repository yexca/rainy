package subsonic

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"rainy/internal/auth"
	"rainy/internal/model"
)

// subsonicUser maps a Rainy user to Subsonic roles: adminRole = isAdmin,
// settingsRole/playlistRole/streamRole = true, downloadRole = canDownload,
// uploadRole/coverArtRole = canEdit (admin or manager); other roles false.
func subsonicUser(u *model.User, folders []int64) User {
	return User{
		Username:          u.Username,
		Email:             u.Email,
		ScrobblingEnabled: true,
		AdminRole:         u.IsAdmin,
		SettingsRole:      true,
		DownloadRole:      u.CanDownload,
		UploadRole:        u.CanEdit(),
		PlaylistRole:      true,
		CoverArtRole:      u.CanEdit(),
		StreamRole:        true,
		Folders:           folders,
	}
}

// folderIDs lists every library id ctx may read.
func (a *API) folderIDs(ctx context.Context) ([]int64, error) {
	libs, err := a.app.Store.ListLibraries(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(libs))
	for _, l := range libs {
		ids = append(ids, l.ID)
	}
	return ids, nil
}

// userFolders lists the libraries u may read: the libraries its grants reach (whole or
// through a folder) when restricted, else every library.
func (a *API) userFolders(ctx context.Context, u *model.User) ([]int64, error) {
	if _, _, restricted := u.RestrictedLibraries(); restricted {
		return u.ReadableLibraries(), nil
	}
	return a.folderIDs(ctx)
}

// applyFolders sets the library access from repeated musicFolderId parameters when present.
// Subsonic has no "every library" setting, so a list naming every library grants all
// libraries, including later ones. Subsonic cannot express folder grants either: a list
// equal to the one getUser reports keeps the access unchanged, and any other list replaces
// it with those whole libraries.
func (a *API) applyFolders(q *request, u *model.User) error {
	var ids []int64
	for _, v := range q.strs("musicFolderId") {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id <= 0 {
			return newError(codeGeneric, "Invalid value for parameter musicFolderId: %q", v)
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	if _, folders, restricted := u.RestrictedLibraries(); restricted && len(folders) > 0 &&
		slices.Equal(ids, u.ReadableLibraries()) {
		return nil
	}
	all, err := a.folderIDs(q.ctx)
	if err != nil {
		return err
	}
	u.RestrictLibraries, u.LibraryIDs, u.LibraryFolders = false, nil, nil
	for _, id := range all {
		if !slices.Contains(ids, id) {
			u.RestrictLibraries, u.LibraryIDs = true, ids
			break
		}
	}
	return nil
}

// getUser returns a user; non-admins may only look themselves up.
func (a *API) getUser(q *request) (*Response, error) {
	name, err := q.requiredStr("username")
	if err != nil {
		return nil, err
	}
	u := q.user
	if !strings.EqualFold(name, q.user.Username) {
		if !q.user.IsAdmin {
			return nil, errForbidden()
		}
		if u, err = a.app.Store.GetUserByUsername(q.ctx, name); err != nil {
			return nil, notFoundAs(err, "User")
		}
	}
	folders, err := a.userFolders(q.ctx, u)
	if err != nil {
		return nil, err
	}
	resp := newResponse()
	su := a.userResponse(u, folders)
	resp.User = &su
	return resp, nil
}

func (a *API) getUsers(q *request) (*Response, error) {
	if !q.user.IsAdmin {
		return nil, errForbidden()
	}
	users, err := a.app.Store.ListUsers(q.ctx)
	if err != nil {
		return nil, err
	}
	out := make([]User, 0, len(users))
	for i := range users {
		folders, err := a.userFolders(q.ctx, &users[i])
		if err != nil {
			return nil, err
		}
		out = append(out, a.userResponse(&users[i], folders))
	}
	resp := newResponse()
	resp.Users = &Users{Users: out}
	return resp, nil
}

// userResponse converts u; demo mode leaves out email addresses.
func (a *API) userResponse(u *model.User, folders []int64) User {
	su := subsonicUser(u, folders)
	if a.app.Cfg.Demo() {
		su.Email = ""
	}
	return su
}

// passwordParam reads a required password (plain or "enc:<hex>").
func passwordParam(q *request) (string, error) {
	raw := q.params.Get("password")
	if raw == "" {
		return "", errMissing("password")
	}
	pw, ok := decodePassword(raw)
	if !ok {
		return "", newError(codeGeneric, "Invalid password encoding")
	}
	return pw, nil
}

// applyRoles sets the Rainy permission flags from Subsonic role parameters that are
// present (uploadRole or coverArtRole → canManage).
func applyRoles(q *request, u *model.User) error {
	if v, err := q.optBool("adminRole"); err != nil {
		return err
	} else if v != nil {
		u.IsAdmin = *v
	}
	if v, err := q.optBool("downloadRole"); err != nil {
		return err
	} else if v != nil {
		u.CanDownload = *v
	}
	upload, err := q.optBool("uploadRole")
	if err != nil {
		return err
	}
	cover, err := q.optBool("coverArtRole")
	if err != nil {
		return err
	}
	if upload != nil || cover != nil {
		u.CanManage = (upload != nil && *upload) || (cover != nil && *cover)
	}
	return nil
}

func (a *API) createUser(q *request) (*Response, error) {
	if err := requireAccountAuth(q); err != nil {
		return nil, err
	}
	if !q.user.IsAdmin {
		return nil, errForbidden()
	}
	name, err := q.requiredStr("username")
	if err != nil {
		return nil, err
	}
	pw, err := passwordParam(q)
	if err != nil {
		return nil, err
	}
	u := &model.User{Username: name, Email: q.str("email"), CanDownload: true}
	if err := applyRoles(q, u); err != nil {
		return nil, err
	}
	if err := a.applyFolders(q, u); err != nil {
		return nil, err
	}
	if err := a.app.Auth.CreateUser(q.ctx, u, pw); err != nil {
		return nil, err
	}
	return newResponse(), nil
}

// updateUser changes email, password and roles of a user. Admins cannot remove their own
// admin role or leave the server without any administrator.
func (a *API) updateUser(q *request) (*Response, error) {
	if err := requireAccountAuth(q); err != nil {
		return nil, err
	}
	if !q.user.IsAdmin {
		return nil, errForbidden()
	}
	name, err := q.requiredStr("username")
	if err != nil {
		return nil, err
	}
	a.app.UsersMu.Lock()
	defer a.app.UsersMu.Unlock()
	u, err := a.app.Store.GetUserByUsername(q.ctx, name)
	if err != nil {
		return nil, notFoundAs(err, "User")
	}
	wasAdmin := u.IsAdmin
	if q.has("email") {
		u.Email = q.str("email")
	}
	if err := applyRoles(q, u); err != nil {
		return nil, err
	}
	if err := a.applyFolders(q, u); err != nil {
		return nil, err
	}
	if wasAdmin && !u.IsAdmin {
		if u.ID == q.user.ID {
			return nil, newError(codeGeneric, "You cannot remove your own admin role")
		}
		n, err := a.countAdmins(q.ctx)
		if err != nil {
			return nil, err
		}
		if n <= 1 {
			return nil, newError(codeGeneric, "At least one administrator is required")
		}
	}
	// Validate everything before changing anything, so a rejected password does not leave
	// the roles half-applied (and vice versa).
	var newPassword string
	if q.params.Get("password") != "" {
		if newPassword, err = passwordParam(q); err != nil {
			return nil, err
		}
		// As in changePassword: an API key must not set its own account's password, which
		// would skip proving the current one.
		if q.viaAPIKey && u.ID == q.user.ID {
			return nil, newError(codeNotAuthorized, "Password changes require username and password authentication")
		}
		if err := auth.ValidatePassword(newPassword); err != nil {
			return nil, err
		}
	}
	if err := a.app.Store.UpdateUser(q.ctx, u); err != nil {
		return nil, err
	}
	if newPassword != "" {
		if err := a.app.Auth.ChangePassword(q.ctx, u.ID, newPassword); err != nil {
			return nil, err
		}
		_ = a.app.Store.DeleteUserSessions(q.ctx, u.ID)
		_ = a.app.Auth.RevokeAPIKey(q.ctx, u.ID)
	}
	return newResponse(), nil
}

func (a *API) deleteUser(q *request) (*Response, error) {
	if err := requireAccountAuth(q); err != nil {
		return nil, err
	}
	if !q.user.IsAdmin {
		return nil, errForbidden()
	}
	name, err := q.requiredStr("username")
	if err != nil {
		return nil, err
	}
	a.app.UsersMu.Lock()
	defer a.app.UsersMu.Unlock()
	u, err := a.app.Store.GetUserByUsername(q.ctx, name)
	if err != nil {
		return nil, notFoundAs(err, "User")
	}
	if u.ID == q.user.ID {
		return nil, newError(codeGeneric, "You cannot delete yourself")
	}
	if u.IsAdmin {
		n, err := a.countAdmins(q.ctx)
		if err != nil {
			return nil, err
		}
		if n <= 1 {
			return nil, newError(codeGeneric, "At least one administrator is required")
		}
	}
	if err := a.app.Store.DeleteUser(q.ctx, u.ID); err != nil {
		return nil, err
	}
	return newResponse(), nil
}

func (a *API) countAdmins(ctx context.Context) (int, error) {
	users, err := a.app.Store.ListUsers(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, u := range users {
		if u.IsAdmin {
			n++
		}
	}
	return n, nil
}

// changePassword changes the caller's password, or any user's for admins.
// Requires username+password/token auth (never an API key) so a stolen session or leaked
// API key cannot bypass current-password verification.
func (a *API) changePassword(q *request) (*Response, error) {
	if err := requireAccountAuth(q); err != nil {
		return nil, err
	}
	if q.viaAPIKey {
		return nil, newError(codeNotAuthorized, "Password changes require username and password authentication")
	}
	name, err := q.requiredStr("username")
	if err != nil {
		return nil, err
	}
	pw, err := passwordParam(q)
	if err != nil {
		return nil, err
	}
	target := q.user
	if !strings.EqualFold(name, q.user.Username) {
		if !q.user.IsAdmin {
			return nil, errForbidden()
		}
		if target, err = a.app.Store.GetUserByUsername(q.ctx, name); err != nil {
			return nil, notFoundAs(err, "User")
		}
	}
	if err := a.app.Auth.ChangePassword(q.ctx, target.ID, pw); err != nil {
		return nil, err
	}
	_ = a.app.Store.DeleteUserSessions(q.ctx, target.ID)
	_ = a.app.Auth.RevokeAPIKey(q.ctx, target.ID)
	return newResponse(), nil
}
