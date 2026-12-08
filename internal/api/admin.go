package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/mail"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"rainy/internal/auth"
	"rainy/internal/buildinfo"
	"rainy/internal/config"
	"rainy/internal/events"
	"rainy/internal/manage"
	"rainy/internal/model"
	"rainy/internal/scanner"
	"rainy/internal/store"
	"rainy/internal/util"
)

// routesAdmin registers the admin endpoints under /api/admin (paths relative, e.g.
// "/users"); mounted behind auth.RequireAdmin.
//
// Owner: manage agent (D) (docs/architecture/contract.md §7.7).
func (a *API) routesAdmin(r chi.Router) {
	r.Get("/users", a.adminListUsers)
	r.Post("/users", a.adminCreateUser)
	r.Put("/users/{id}", a.adminUpdateUser)
	r.Delete("/users/{id}", a.adminDeleteUser)
	r.Delete("/users/{id}/totp", a.adminResetTOTP)
	r.Get("/libraries", a.adminListLibraries)
	r.Post("/libraries", a.adminCreateLibrary)
	r.Put("/libraries/{id}", a.adminUpdateLibrary)
	r.Delete("/libraries/{id}", a.adminDeleteLibrary)
	r.Post("/libraries/{id}/restore", a.adminRestoreLibrary)
	r.Post("/libraries/{id}/purge", a.adminPurgeLibrary)
	r.Get("/scan", a.adminScanStatus)
	r.Post("/scan", a.adminStartScan)
	r.Get("/settings", a.adminGetSettings)
	r.Put("/settings", a.adminPutSettings)
	r.Get("/stats", a.adminStats)
	r.Get("/system", a.adminSystem)
	r.Post("/cache/clear", a.adminClearCache)
	r.Get("/ytdlp", a.adminYtdlp)
	r.Post("/ytdlp/check", a.adminYtdlpCheck)
	r.Post("/ytdlp/install", a.adminYtdlpInstall)
	r.Put("/ytdlp/cookies/{site}", a.adminSetCookies)
	r.Delete("/ytdlp/cookies/{site}", a.adminDeleteCookies)
	r.Get("/ytdlp/bilibili/qr", a.adminBilibiliQR)
	r.Post("/ytdlp/bilibili/qr", a.adminStartBilibiliQR)
	r.Delete("/ytdlp/bilibili/qr", a.adminCancelBilibiliQR)
	r.Get("/scrobbling", a.adminScrobbling)
	r.Put("/scrobbling/lastfm", a.adminScrobblingLastfm)
	r.Get("/sources", a.adminSources)
	r.Post("/sources", a.adminImportSource)
	r.Put("/sources/order", a.adminReorderSources)
	r.Put("/sources/{id}", a.adminUpdateSource)
	r.Delete("/sources/{id}", a.adminDeleteSource)
	r.Post("/sources/{id}/reload", a.adminReloadSource)
	r.Post("/sources/{id}/refresh", a.adminRefreshSource)
}

// ---- users

type userBody struct {
	Username          *string                `json:"username"`
	Password          *string                `json:"password"`
	DisplayName       *string                `json:"displayName"`
	Email             *string                `json:"email"`
	IsAdmin           *bool                  `json:"isAdmin"`
	CanManage         *bool                  `json:"canManage"`
	CanDownload       *bool                  `json:"canDownload"`
	RestrictLibraries *bool                  `json:"restrictLibraries"`
	LibraryIDs        *[]int64               `json:"libraryIds"`
	LibraryFolders    *[]model.LibraryFolder `json:"libraryFolders"`
}

const maxProfileField = 200

// applyProfile validates and copies the profile, permission flags and library access from b
// into u.
func (b *userBody) applyProfile(u *model.User) error {
	if b.DisplayName != nil {
		v := strings.TrimSpace(*b.DisplayName)
		if utf8.RuneCountInString(v) > maxProfileField {
			return badRequest("display name is too long")
		}
		u.DisplayName = v
	}
	if b.Email != nil {
		v := strings.TrimSpace(*b.Email)
		if len(v) > maxProfileField {
			return badRequest("e-mail is too long")
		}
		if v != "" {
			if addr, err := mail.ParseAddress(v); err != nil || addr.Address != v {
				return badRequest("invalid e-mail address")
			}
		}
		u.Email = v
	}
	if b.IsAdmin != nil {
		u.IsAdmin = *b.IsAdmin
	}
	if b.CanManage != nil {
		u.CanManage = *b.CanManage
	}
	if b.CanDownload != nil {
		u.CanDownload = *b.CanDownload
	}
	if b.RestrictLibraries != nil {
		u.RestrictLibraries = *b.RestrictLibraries
	}
	if b.LibraryIDs != nil {
		if len(*b.LibraryIDs) > maxIDsPerRequest {
			return badRequest("at most %d libraries", maxIDsPerRequest)
		}
		u.LibraryIDs = append([]int64{}, *b.LibraryIDs...)
	}
	if b.LibraryFolders != nil {
		if len(*b.LibraryFolders) > maxIDsPerRequest {
			return badRequest("at most %d folders", maxIDsPerRequest)
		}
		for _, f := range *b.LibraryFolders {
			if _, ok := model.CleanFolderPath(f.Path); !ok {
				return badRequest("invalid folder")
			}
		}
		u.LibraryFolders = append([]model.LibraryFolder{}, *b.LibraryFolders...)
	}
	return nil
}

func (a *API) adminListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := a.app.Store.ListUsers(r.Context())
	if err != nil {
		writeErr(w, r, err)
		return
	}
	if a.demo() {
		for i := range users {
			users[i].Email = ""
		}
	}
	writeJSON(w, http.StatusOK, nonNil(users))
}

func (a *API) adminCreateUser(w http.ResponseWriter, r *http.Request) {
	var body userBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	if body.Username == nil || body.Password == nil {
		writeErr(w, r, badRequest("username and password are required"))
		return
	}
	u := &model.User{Username: *body.Username, CanDownload: true}
	if err := body.applyProfile(u); err != nil {
		writeErr(w, r, err)
		return
	}
	if err := a.app.Auth.CreateUser(r.Context(), u, *body.Password); err != nil {
		writeErr(w, r, err)
		return
	}
	created, err := a.app.Store.GetUser(r.Context(), u.ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

// countAdmins returns the number of administrators.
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

func (a *API) adminUpdateUser(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	me := userFrom(r)
	var body userBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	a.app.UsersMu.Lock()
	defer a.app.UsersMu.Unlock()
	u, err := a.app.Store.GetUser(ctx, chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	wasAdmin := u.IsAdmin
	if body.Username != nil {
		name := strings.TrimSpace(*body.Username)
		if err := auth.ValidateUsername(name); err != nil {
			writeErr(w, r, err)
			return
		}
		u.Username = name
	}
	if err := body.applyProfile(u); err != nil {
		writeErr(w, r, err)
		return
	}
	if wasAdmin && !u.IsAdmin {
		if u.ID == me.ID {
			writeErr(w, r, forbidden("you cannot remove your own administrator role"))
			return
		}
		n, err := a.countAdmins(ctx)
		if err != nil {
			writeErr(w, r, err)
			return
		}
		if n <= 1 {
			writeErr(w, r, newError(http.StatusConflict, CodeConflict, "at least one administrator is required"))
			return
		}
	}
	if body.Password != nil {
		// Your own password needs the current one (PUT /me/password), so a stolen session or
		// API key cannot set a new one here and take the account over.
		if u.ID == me.ID {
			writeErr(w, r, forbidden("change your own password in Settings → Account"))
			return
		}
		if err := auth.ValidatePassword(*body.Password); err != nil {
			writeErr(w, r, err)
			return
		}
	}
	if err := a.app.Store.UpdateUser(ctx, u); err != nil {
		writeErr(w, r, err)
		return
	}
	if body.Password != nil {
		if err := a.app.Auth.ChangePassword(ctx, u.ID, *body.Password); err != nil {
			writeErr(w, r, err)
			return
		}
		// Someone else's password was reset: sign them out everywhere and revoke their API key.
		if err := a.app.Store.DeleteUserSessions(ctx, u.ID); err != nil {
			slog.Warn("admin: revoking sessions after password reset", "user", u.ID, "err", err)
		}
		if err := a.app.Auth.RevokeAPIKey(ctx, u.ID); err != nil {
			slog.Warn("admin: revoking api key after password reset", "user", u.ID, "err", err)
		}
	}
	updated, err := a.app.Store.GetUser(ctx, u.ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (a *API) adminDeleteUser(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	a.app.UsersMu.Lock()
	defer a.app.UsersMu.Unlock()
	if id == userFrom(r).ID {
		writeErr(w, r, forbidden("you cannot delete your own account"))
		return
	}
	u, err := a.app.Store.GetUser(ctx, id)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	if u.IsAdmin {
		n, err := a.countAdmins(ctx)
		if err != nil {
			writeErr(w, r, err)
			return
		}
		if n <= 1 {
			writeErr(w, r, newError(http.StatusConflict, CodeConflict, "at least one administrator is required"))
			return
		}
	}
	if err := a.app.Store.DeleteUser(ctx, id); err != nil {
		writeErr(w, r, err)
		return
	}
	writeNoContent(w)
}

// ---- libraries

// LibraryInfo is a library with its status (GET /api/admin/libraries). TrackCount counts
// the playable tracks of an active library and the songs a removed library keeps.
type LibraryInfo struct {
	model.Library
	TrackCount int  `json:"trackCount"`
	Exists     bool `json:"exists"`
	Writable   bool `json:"writable"`
}

func (a *API) libraryInfos(ctx context.Context) ([]LibraryInfo, error) {
	libs, err := a.app.Store.ListLibrariesWithRemoved(ctx)
	if err != nil {
		return nil, err
	}
	counts, err := a.app.Store.LibraryTrackCounts(ctx)
	if err != nil {
		return nil, err
	}
	kept, err := a.app.Store.LibraryKeptCounts(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]LibraryInfo, len(libs))
	for i, l := range libs {
		n := counts[l.ID]
		if l.Removed() {
			n = kept[l.ID]
		}
		out[i] = a.libraryInfo(l, n)
		if a.demo() {
			out[i].Path = "" // a host path
		}
	}
	return out, nil
}

func (a *API) libraryInfo(l model.Library, count int) LibraryInfo {
	info := LibraryInfo{Library: l, TrackCount: count}
	if fi, err := os.Stat(l.Path); err == nil && fi.IsDir() {
		info.Exists = true
		// Demo mode is read-only: never probe library directories by creating temp files.
		if !a.demo() {
			info.Writable = manage.DirWritable(l.Path)
		}
	}
	return info
}

func (a *API) adminListLibraries(w http.ResponseWriter, r *http.Request) {
	infos, err := a.libraryInfos(r.Context())
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, nonNil(infos))
}

type libraryBody struct {
	Name    *string `json:"name"`
	Path    *string `json:"path"`
	Program *bool   `json:"program"` // a program library: every track is a program episode
}

// validateLibraryPath cleans p and checks that it is an existing directory that does not
// overlap another active library (excluding id) or the data directory. Removed libraries
// do not count: adding the folder of one restores it (adminCreateLibrary).
func (a *API) validateLibraryPath(ctx context.Context, p string, id int64) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return "", badRequest("path is required")
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", badRequest("invalid path")
	}
	abs = filepath.Clean(abs)
	fi, err := os.Stat(abs)
	if err != nil || !fi.IsDir() {
		return "", badRequest("path does not exist or is not a directory (inside docker, mount the folder and use its container path, e.g. /music2)")
	}
	overlaps := func(x, y string) bool {
		x, y = canonicalPath(x), canonicalPath(y)
		return util.IsWithin(x, y) || util.IsWithin(y, x)
	}
	if overlaps(abs, a.app.Cfg.DataDir) {
		return "", badRequest("a library cannot overlap the data directory")
	}
	libs, err := a.app.Store.ListLibraries(ctx)
	if err != nil {
		return "", err
	}
	for _, l := range libs {
		if l.ID != id && overlaps(abs, l.Path) {
			return "", newError(http.StatusConflict, CodeConflict, "the folder overlaps another library; libraries cannot be nested")
		}
	}
	return abs, nil
}

// canonicalPath returns p absolute, cleaned and with symlinks resolved (as far as they
// exist), lower-cased on Windows where paths are case-insensitive — suitable for
// comparing library roots.
func canonicalPath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	p = filepath.Clean(p)
	if runtime.GOOS == "windows" {
		p = strings.ToLower(p)
	}
	return p
}

func libraryName(name *string, path string) (string, error) {
	n := ""
	if name != nil {
		n = strings.TrimSpace(*name)
	}
	if n == "" {
		n = filepath.Base(path)
	}
	if utf8.RuneCountInString(n) > maxProfileField {
		return "", badRequest("name is too long")
	}
	return n, nil
}

// startLibraryScan starts a quick scan of a library (ignoring a running scan).
func (a *API) startLibraryScan(id int64) {
	err := a.app.Scanner.Start(context.Background(), scanner.Options{LibraryID: id})
	if err != nil && !errors.Is(err, scanner.ErrScanInProgress) {
		slog.Warn("admin: starting library scan", "library", id, "err", err)
	}
}

func (a *API) adminCreateLibrary(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var body libraryBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	if body.Path == nil {
		writeErr(w, r, badRequest("path is required"))
		return
	}
	// The overlap check and the insert run under libraryRootsMu, so two concurrent changes
	// cannot both pass validation and store overlapping roots. A new library needs no scan
	// lock: nothing scans or moves files in it yet.
	libraryRootsMu.Lock()
	path, err := a.validateLibraryPath(ctx, *body.Path, 0)
	if err != nil {
		libraryRootsMu.Unlock()
		writeErr(w, r, err)
		return
	}
	name, err := libraryName(body.Name, path)
	if err != nil {
		libraryRootsMu.Unlock()
		writeErr(w, r, err)
		return
	}
	lib := &model.Library{Name: name, Path: path, Program: body.Program != nil && *body.Program}
	removed, err := a.removedLibraryAt(ctx, path)
	if err != nil {
		libraryRootsMu.Unlock()
		writeErr(w, r, err)
		return
	}
	if removed != nil {
		libraryRootsMu.Unlock()
		// The folder of a removed library: bring it back with its songs and their user data.
		removed.Name, removed.Program = lib.Name, lib.Program
		a.restoreLibrary(w, r, removed)
		return
	}
	err = a.app.Store.CreateLibrary(context.WithoutCancel(ctx), lib)
	libraryRootsMu.Unlock()
	if err != nil {
		writeErr(w, r, err)
		return
	}
	a.startLibraryScan(lib.ID)
	a.app.Bus.Publish(events.Library("libraries"))
	writeJSON(w, http.StatusCreated, a.libraryInfo(*lib, 0))
}

// libraryParam returns the library {id}, active or removed.
func (a *API) libraryParam(r *http.Request) (*model.Library, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return nil, notFound("library not found")
	}
	return a.app.Store.GetLibraryWithRemoved(r.Context(), id)
}

// errLibraryRemoved answers a change to a removed library other than restore and purge.
var errLibraryRemoved = newError(http.StatusConflict, CodeConflict, "the library is removed; restore it first")

// removedLibraryAt returns the removed library whose folder is path, or nil.
func (a *API) removedLibraryAt(ctx context.Context, path string) (*model.Library, error) {
	libs, err := a.app.Store.ListLibrariesWithRemoved(ctx)
	if err != nil {
		return nil, err
	}
	for i := range libs {
		if libs[i].Removed() && canonicalPath(libs[i].Path) == canonicalPath(path) {
			return &libs[i], nil
		}
	}
	return nil, nil
}

func (a *API) adminUpdateLibrary(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	lib, err := a.libraryParam(r)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	if lib.Removed() {
		writeErr(w, r, errLibraryRemoved)
		return
	}
	var body libraryBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	pathChanged := false
	if body.Path != nil {
		libraryRootsMu.Lock()
		defer libraryRootsMu.Unlock()
		p, err := a.validateLibraryPath(ctx, *body.Path, lib.ID)
		if err != nil {
			writeErr(w, r, err)
			return
		}
		if pathChanged = p != lib.Path; pathChanged {
			// A file operation or scan running on the old root must finish first: its
			// rescans would otherwise read the new root and mark the tracks missing.
			unlock, err := a.lockLibraries(r)
			if err != nil {
				writeErr(w, r, err)
				return
			}
			defer unlock()
			ctx = context.WithoutCancel(ctx)
		}
		lib.Path = p
	}
	if body.Name != nil {
		if lib.Name, err = libraryName(body.Name, lib.Path); err != nil {
			writeErr(w, r, err)
			return
		}
	}
	if body.Program != nil {
		lib.Program = *body.Program
	}
	if err := a.app.Store.UpdateLibrary(ctx, lib); err != nil {
		writeErr(w, r, err)
		return
	}
	if pathChanged {
		a.startLibraryScan(lib.ID)
	}
	a.app.Bus.Publish(events.Library("libraries"))
	counts, _ := a.app.Store.LibraryTrackCounts(ctx)
	writeJSON(w, http.StatusOK, a.libraryInfo(*lib, counts[lib.ID]))
}

// libraryRootsMu serialises the changes that add or move a library root (create, path
// change, restore), so concurrent requests cannot both pass the overlap check.
var libraryRootsMu sync.Mutex

// adminLockTimeout bounds how long library changes wait for the library lock.
var adminLockTimeout = 15 * time.Second

// lockLibraries takes the scanner's library lock (keeping scans and file operations out
// while a library row changes), giving up with 409 when a scan or a file operation holds
// it for longer than adminLockTimeout.
func (a *API) lockLibraries(r *http.Request) (func(), error) {
	if a.app.Scanner.Status().Scanning {
		return nil, newError(http.StatusConflict, CodeConflict, "a scan is running; try again when it has finished")
	}
	ctx, cancel := context.WithTimeout(r.Context(), adminLockTimeout)
	defer cancel()
	unlock, err := a.app.Scanner.TryLockLibrary(ctx)
	if err != nil {
		if r.Context().Err() != nil {
			return nil, r.Context().Err()
		}
		return nil, newError(http.StatusConflict, CodeConflict, "the library is busy (a scan or a file operation is running); try again later")
	}
	return unlock, nil
}

func (a *API) adminDeleteLibrary(w http.ResponseWriter, r *http.Request) {
	lib, err := a.libraryParam(r)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	unlock, err := a.lockLibraries(r)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	// Nothing is deleted: the songs stay as missing tracks with their user data until the
	// folder is added again, their files appear in another library, or a purge.
	err = a.app.Scanner.RemoveLibrary(context.WithoutCancel(r.Context()), lib.ID)
	unlock()
	if err != nil {
		writeErr(w, r, err)
		return
	}
	a.app.Bus.Publish(events.Library("libraries"))
	writeNoContent(w)
}

// adminRestoreLibrary makes a removed library active again and scans it.
func (a *API) adminRestoreLibrary(w http.ResponseWriter, r *http.Request) {
	lib, err := a.libraryParam(r)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	if !lib.Removed() {
		writeErr(w, r, newError(http.StatusConflict, CodeConflict, "the library is not removed"))
		return
	}
	a.restoreLibrary(w, r, lib)
}

// restoreLibrary restores the removed library lib with its (possibly changed) name and
// program flag, starts a scan that brings its songs back at their paths, and answers 200
// with the library. Its folder must exist and not overlap an active library.
func (a *API) restoreLibrary(w http.ResponseWriter, r *http.Request, lib *model.Library) {
	libraryRootsMu.Lock()
	defer libraryRootsMu.Unlock()
	if _, err := a.validateLibraryPath(r.Context(), lib.Path, lib.ID); err != nil {
		writeErr(w, r, err)
		return
	}
	unlock, err := a.lockLibraries(r)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	err = a.app.Store.RestoreLibrary(context.WithoutCancel(r.Context()), lib)
	unlock()
	if err != nil {
		writeErr(w, r, err)
		return
	}
	a.startLibraryScan(lib.ID)
	a.app.Bus.Publish(events.Library("libraries"))
	writeJSON(w, http.StatusOK, a.libraryInfo(*lib, 0))
}

// adminPurgeLibrary permanently deletes a removed library's songs and their user data,
// after a database snapshot; without the snapshot nothing is deleted.
func (a *API) adminPurgeLibrary(w http.ResponseWriter, r *http.Request) {
	lib, err := a.libraryParam(r)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	if !lib.Removed() {
		writeErr(w, r, newError(http.StatusConflict, CodeConflict, "only a removed library can be deleted permanently; remove it first"))
		return
	}
	snapshot, err := a.app.BeforePurge(r.Context())
	if err != nil {
		slog.Error("admin: backing up the database before purging a library", "library", lib.ID, "err", err)
		writeErr(w, r, newError(http.StatusInternalServerError, CodeInternal,
			"the database could not be backed up, so nothing was deleted; check the free space of the data volume"))
		return
	}
	slog.Info("database backed up before purging a library", "library", lib.ID, "backup", snapshot)
	unlock, err := a.lockLibraries(r)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	err = a.app.Store.PurgeLibrary(context.WithoutCancel(r.Context()), lib.ID)
	unlock()
	if err != nil {
		writeErr(w, r, err)
		return
	}
	a.app.Bus.Publish(events.Library("libraries"))
	writeJSON(w, http.StatusOK, map[string]string{"backup": snapshot})
}

// ---- scan

// scanStatus is the scanner status as the native API returns it. Demo mode leaves out
// lastError: it is a raw error that can name a library's host path.
func (a *API) scanStatus() scanner.Status {
	st := a.app.Scanner.Status()
	if a.demo() {
		st.LastError = ""
	}
	return st
}

func (a *API) adminScanStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.scanStatus())
}

func (a *API) adminStartScan(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Full      bool  `json:"full"`
		LibraryID int64 `json:"libraryId"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	if body.LibraryID < 0 {
		writeErr(w, r, badRequest("invalid libraryId"))
		return
	}
	if body.LibraryID > 0 {
		if _, err := a.app.Store.GetLibrary(r.Context(), body.LibraryID); err != nil {
			writeErr(w, r, err)
			return
		}
	}
	if err := a.app.Scanner.Start(r.Context(), scanner.Options{Full: body.Full, LibraryID: body.LibraryID}); err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, a.scanStatus())
}

// ---- settings

func (a *API) adminGetSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.app.Settings(r.Context()))
}

// mergeSettings applies a partial JSON object to cur (unknown keys and wrong types are
// rejected) and validates the result.
func mergeSettings(cur model.Settings, patch map[string]json.RawMessage) (model.Settings, error) {
	base, err := json.Marshal(cur)
	if err != nil {
		return cur, err
	}
	fields := map[string]json.RawMessage{}
	if err := json.Unmarshal(base, &fields); err != nil {
		return cur, err
	}
	for k, v := range patch {
		if _, ok := fields[k]; !ok {
			return cur, badRequest("unknown setting %q", k)
		}
		fields[k] = v
	}
	merged, err := json.Marshal(fields)
	if err != nil {
		return cur, err
	}
	out := cur
	dec := json.NewDecoder(strings.NewReader(string(merged)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		var te *json.UnmarshalTypeError
		if errors.As(err, &te) {
			return cur, badRequest("invalid value for %s", te.Field)
		}
		return cur, badRequest("invalid settings: %v", err)
	}
	return out, validateSettings(&out)
}

// validateSettings checks and normalizes settings in place.
func validateSettings(s *model.Settings) error {
	d, err := config.ParseDuration(s.ScanInterval)
	if err != nil || d < 0 {
		return badRequest("scanInterval must be a duration such as 30m, 1h or 1d (0 disables)")
	}
	if d > 0 && d < time.Minute {
		return badRequest("scanInterval must be at least 1m (or 0 to disable)")
	}
	s.ScanInterval = model.FormatDuration(d)
	s.TranscodeFormat = strings.ToLower(strings.TrimSpace(s.TranscodeFormat))
	switch s.TranscodeFormat {
	case "mp3", "opus", "aac":
	default:
		return badRequest("transcodeFormat must be mp3, opus or aac")
	}
	if s.TranscodeBitrate < 32 || s.TranscodeBitrate > 320 {
		return badRequest("transcodeBitrate must be between 32 and 320 kbps")
	}
	s.RenamePattern = strings.TrimSpace(s.RenamePattern)
	if _, err := manage.ParsePattern(s.RenamePattern); err != nil {
		return badRequest("renamePattern: %s", strings.TrimPrefix(err.Error(), store.ErrInvalid.Error()+": "))
	}
	if utf8.RuneCountInString(s.GenreSeparators) > 16 {
		return badRequest("genreSeparators is too long")
	}
	if utf8.RuneCountInString(s.ArtistSeparators) > 64 {
		return badRequest("artistSeparators is too long")
	}
	s.ArtistSeparators = strings.Join(strings.Fields(s.ArtistSeparators), " ")
	if utf8.RuneCountInString(s.ArtistSplitExceptions) > 4000 {
		return badRequest("artistSplitExceptions is too long")
	}
	var names []string
	seen := map[string]bool{}
	for _, n := range s.ArtistSplitExceptionList() {
		if !seen[strings.ToLower(n)] {
			seen[strings.ToLower(n)] = true
			names = append(names, n)
		}
	}
	s.ArtistSplitExceptions = strings.Join(names, "\n")
	if len(s.IgnoredArticles) > 500 {
		return badRequest("ignoredArticles is too long")
	}
	s.IgnoredArticles = strings.Join(strings.Fields(s.IgnoredArticles), " ")
	var patterns []string
	for _, p := range strings.Split(s.CoverArtFiles, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if strings.ContainsAny(p, `/\`) {
			return badRequest("coverArtFiles: %q must be a file name pattern without directories", p)
		}
		if _, err := filepath.Match(p, "x"); err != nil {
			return badRequest("coverArtFiles: invalid pattern %q", p)
		}
		patterns = append(patterns, p)
	}
	if len(patterns) == 0 {
		return badRequest("coverArtFiles needs at least one pattern")
	}
	s.CoverArtFiles = strings.Join(patterns, ",")
	switch s.LyricsPriority = strings.ToLower(strings.TrimSpace(s.LyricsPriority)); s.LyricsPriority {
	case "":
		s.LyricsPriority = model.LyricsPriorityLRC
	case model.LyricsPriorityLRC, model.LyricsPriorityEmbedded:
	default:
		return badRequest("lyricsPriority must be lrc or embedded")
	}
	switch s.LxSourceMode = strings.TrimSpace(s.LxSourceMode); s.LxSourceMode {
	case "":
		s.LxSourceMode = model.LxSourceModeAuto
	case model.LxSourceModeAuto, model.LxSourceModeFixed:
	default:
		return badRequest("lxSourceMode must be auto or fixed")
	}
	if s.LxSourceID = strings.TrimSpace(s.LxSourceID); !sourceIDPattern.MatchString(s.LxSourceID) {
		return badRequest("lxSourceId is not a source id")
	}
	return nil
}

// sourceIDPattern matches lx source ids (util.NewID) and "".
var sourceIDPattern = regexp.MustCompile(`^[0-9A-Za-z_-]{0,64}$`)

func (a *API) adminPutSettings(w http.ResponseWriter, r *http.Request) {
	var patch map[string]json.RawMessage
	if err := decodeJSON(w, r, &patch); err != nil {
		writeErr(w, r, err)
		return
	}
	// Read, merge and save under one lock: SaveSettings stores every field, so an update
	// merged over a snapshot another update is replacing would undo that update.
	a.app.SettingsMu.Lock()
	next, err := mergeSettings(a.app.Settings(r.Context()), patch)
	if err == nil {
		err = a.app.Store.SaveSettings(r.Context(), next)
	}
	saved := a.app.Settings(r.Context())
	a.app.SettingsMu.Unlock()
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

// ---- stats & system

func (a *API) adminStats(w http.ResponseWriter, r *http.Request) {
	st, err := a.app.Store.Stats(r.Context())
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// FFmpegInfo describes the transcoder binary.
type FFmpegInfo struct {
	Available bool   `json:"available"`
	Version   string `json:"version"`
	Path      string `json:"path"`
}

// SystemInfo is the response of GET /api/admin/system.
type SystemInfo struct {
	Version   string        `json:"version"`
	Commit    string        `json:"commit"`
	BuildDate string        `json:"buildDate"`
	GoVersion string        `json:"goVersion"`
	OS        string        `json:"os"`
	Arch      string        `json:"arch"`
	UptimeSec int64         `json:"uptimeSec"`
	DataDir   string        `json:"dataDir"`
	DBSize    int64         `json:"dbSize"`
	CacheSize int64         `json:"cacheSize"`
	TrashSize int64         `json:"trashSize"`
	FFmpeg    FFmpegInfo    `json:"ffmpeg"`
	Libraries []LibraryInfo `json:"libraries"`
}

func fileSize(p string) int64 {
	if fi, err := os.Stat(p); err == nil {
		return fi.Size()
	}
	return 0
}

func (a *API) adminSystem(w http.ResponseWriter, r *http.Request) {
	cfg := a.app.Cfg
	libs, err := a.libraryInfos(r.Context())
	if err != nil {
		writeErr(w, r, err)
		return
	}
	db := cfg.DBPath()
	cache, _ := util.DirSize(cfg.CacheDir()) // partial or 0 when unreadable or missing
	trash, _ := util.DirSize(cfg.TrashDir())
	info := SystemInfo{
		Version: buildinfo.Version, Commit: buildinfo.Commit, BuildDate: buildinfo.BuildDate,
		GoVersion: buildinfo.GoVersion(), OS: runtime.GOOS, Arch: runtime.GOARCH,
		UptimeSec: int64(time.Since(a.app.StartedAt).Seconds()),
		DataDir:   cfg.DataDir,
		DBSize:    fileSize(db) + fileSize(db+"-wal") + fileSize(db+"-shm"),
		CacheSize: cache,
		TrashSize: trash,
		FFmpeg:    FFmpegInfo{Path: a.app.Transcoder.Path()},
		Libraries: nonNil(libs),
	}
	if a.demo() {
		info.DataDir, info.FFmpeg.Path = "", "" // host paths
	}
	if a.app.Transcoder.Available() {
		info.FFmpeg.Available = true
		info.FFmpeg.Version = a.app.Transcoder.Version()
	}
	writeJSON(w, http.StatusOK, info)
}

func (a *API) adminClearCache(w http.ResponseWriter, r *http.Request) {
	freed, err := a.app.Artwork.ClearCache()
	if err != nil {
		writeErr(w, r, fmt.Errorf("clearing the artwork cache: %w", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"freed": freed})
}
