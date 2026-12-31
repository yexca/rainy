package subsonic

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"rainy/internal/auth"
	"rainy/internal/model"
)

func subsonicUser(u *model.User, folders []int64, download bool) User {
	return User{
		Username:          u.Username,
		Email:             u.Email,
		ScrobblingEnabled: true,
		AdminRole:         u.IsAdmin,
		SettingsRole:      true,
		DownloadRole:      download,
		UploadRole:        u.CanEdit(),
		PlaylistRole:      true,
		CoverArtRole:      u.CanEdit(),
		StreamRole:        true,
		Folders:           folders,
	}
}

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

func (a *API) userFolders(ctx context.Context, u *model.User) ([]int64, error) {
	if _, _, restricted := u.RestrictedLibraries(); restricted {
		return u.ReadableLibraries(), nil
	}
	return a.folderIDs(ctx)
}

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
	su := q.userResponse(u, folders)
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
		out = append(out, q.userResponse(&users[i], folders))
	}
	resp := newResponse()
	resp.Users = &Users{Users: out}
	return resp, nil
}

func (q *request) userResponse(u *model.User, folders []int64) User {
	su := subsonicUser(u, folders, q.mayDownload(u))
	if q.api.app.Cfg.Demo() {
		su.Email = ""
	}
	return su
}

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
	if v, err := q.optBool("uploadRole"); err != nil {
		return err
	} else if v != nil {
		u.CanManage = *v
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
	wasAdmin, couldDownload := u.IsAdmin, u.CanDownload
	if q.has("email") {
		u.Email = q.str("email")
	}
	if err := applyRoles(q, u); err != nil {
		return nil, err
	}
	if couldDownload && !q.appSettings().EnableDownloads {
		u.CanDownload = true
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
	var newPassword string
	if q.params.Get("password") != "" {
		if newPassword, err = passwordParam(q); err != nil {
			return nil, err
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

func (a *API) changePassword(q *request) (*Response, error) {
	if err := requireAccountAuth(q); err != nil {
		return nil, err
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
