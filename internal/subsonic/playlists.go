package subsonic

import (
	"strconv"
	"strings"

	"rainy/internal/model"
	"rainy/internal/store"
)

func (a *API) getPlaylists(q *request) (*Response, error) {
	userID := q.user.ID
	if name := q.str("username"); name != "" && !strings.EqualFold(name, q.user.Username) {
		if !q.user.IsAdmin {
			return nil, errForbidden()
		}
		other, err := a.app.Store.GetUserByUsername(q.ctx, name)
		if err != nil {
			return nil, notFoundAs(err, "User")
		}
		userID = other.ID
	}
	pls, err := a.app.Store.ListPlaylists(q.ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]Playlist, 0, len(pls))
	for i := range pls {
		if userID != q.user.ID && pls[i].OwnerID != userID {
			continue
		}
		out = append(out, playlistOf(&pls[i], q.user))
	}
	resp := newResponse()
	resp.Playlists = &Playlists{Playlists: out}
	return resp, nil
}

func (a *API) playlistResponse(q *request, id string) (*Response, error) {
	p, err := a.app.Store.GetPlaylist(q.ctx, id)
	if err != nil {
		return nil, notFoundAs(err, "Playlist")
	}
	if !canReadPlaylist(p, q.user) {
		return nil, errNotFound("Playlist")
	}
	tracks, err := a.app.Store.PlaylistTracks(q.ctx, id, q.user.ID)
	if err != nil {
		return nil, err
	}
	resp := newResponse()
	resp.Playlist = &PlaylistWithSongs{Playlist: playlistOf(p, q.user), Entries: q.children(tracks)}
	return resp, nil
}

func (a *API) getPlaylist(q *request) (*Response, error) {
	id, err := q.requiredStr("id")
	if err != nil {
		return nil, err
	}
	return a.playlistResponse(q, id)
}

func (a *API) writablePlaylist(q *request, id string) (*model.Playlist, error) {
	p, err := a.app.Store.GetPlaylist(q.ctx, id)
	if err != nil {
		return nil, notFoundAs(err, "Playlist")
	}
	if !canReadPlaylist(p, q.user) {
		return nil, errNotFound("Playlist")
	}
	if !canModifyPlaylist(p, q.user) {
		return nil, errForbidden()
	}
	return p, nil
}

const (
	maxPlaylistNameRunes    = 200
	maxPlaylistCommentRunes = 2000
	maxPlaylistBatchIDs     = store.MaxPlaylistTracks
)

func (a *API) createPlaylist(q *request) (*Response, error) {
	songIDs := q.strs("songId")
	if len(songIDs) > maxPlaylistBatchIDs {
		return nil, newError(codeGeneric, "Too many songs for a playlist (maximum %d)", maxPlaylistBatchIDs)
	}
	if id := q.str("playlistId"); id != "" {
		p, err := a.writablePlaylist(q, id)
		if err != nil {
			return nil, err
		}
		if name := q.str("name"); name != "" && name != p.Name {
			if len([]rune(name)) > maxPlaylistNameRunes {
				return nil, newError(codeGeneric, "Playlist name is too long (maximum %d characters)", maxPlaylistNameRunes)
			}
			if _, err := a.app.Store.UpdatePlaylist(q.ctx, id, store.PlaylistChanges{Name: &name}); err != nil {
				return nil, err
			}
		}
		if _, err := a.app.Store.SetPlaylistTracks(q.ctx, id, songIDs, nil); err != nil {
			return nil, err
		}
		return a.playlistResponse(q, id)
	}
	name, err := q.requiredStr("name")
	if err != nil {
		return nil, err
	}
	if len([]rune(name)) > maxPlaylistNameRunes {
		return nil, newError(codeGeneric, "Playlist name is too long (maximum %d characters)", maxPlaylistNameRunes)
	}
	p := &model.Playlist{Name: name, OwnerID: q.user.ID}
	if err := a.app.Store.CreatePlaylist(q.ctx, p, songIDs); err != nil {
		return nil, err
	}
	return a.playlistResponse(q, p.ID)
}

func (a *API) updatePlaylist(q *request) (*Response, error) {
	id, err := q.requiredStr("playlistId")
	if err != nil {
		return nil, err
	}
	if _, err := a.writablePlaylist(q, id); err != nil {
		return nil, err
	}
	public, err := q.optBool("public")
	if err != nil {
		return nil, err
	}
	rawRemove := q.strs("songIndexToRemove")
	if len(rawRemove) > maxPlaylistBatchIDs {
		return nil, newError(codeGeneric, "Too many song indexes to remove (maximum %d)", maxPlaylistBatchIDs)
	}
	add := q.strs("songIdToAdd")
	if len(add) > maxPlaylistBatchIDs {
		return nil, newError(codeGeneric, "Too many songs to add (maximum %d)", maxPlaylistBatchIDs)
	}
	var remove []int
	for _, v := range rawRemove {
		n, err := strconv.Atoi(v)
		if err != nil {
			return nil, newError(codeGeneric, "Invalid value for parameter songIndexToRemove: %q", v)
		}
		remove = append(remove, n)
	}
	changes := store.PlaylistChanges{Public: public}
	if name := q.str("name"); name != "" {
		if len([]rune(name)) > maxPlaylistNameRunes {
			return nil, newError(codeGeneric, "Playlist name is too long (maximum %d characters)", maxPlaylistNameRunes)
		}
		changes.Name = &name
	}
	if q.has("comment") {
		comment := q.params.Get("comment")
		if len([]rune(comment)) > maxPlaylistCommentRunes {
			return nil, newError(codeGeneric, "Playlist comment is too long (maximum %d characters)", maxPlaylistCommentRunes)
		}
		changes.Comment = &comment
	}
	if changes != (store.PlaylistChanges{}) {
		if _, err := a.app.Store.UpdatePlaylist(q.ctx, id, changes); err != nil {
			return nil, err
		}
	}
	if len(remove) > 0 {
		if _, err := a.app.Store.RemovePlaylistPositions(q.ctx, id, remove, nil, false); err != nil {
			return nil, err
		}
	}
	if len(add) > 0 {
		if _, err := a.app.Store.AppendPlaylistTracks(q.ctx, id, add); err != nil {
			return nil, err
		}
	}
	return newResponse(), nil
}

func (a *API) deletePlaylist(q *request) (*Response, error) {
	id, err := q.requiredStr("id")
	if err != nil {
		return nil, err
	}
	if _, err := a.writablePlaylist(q, id); err != nil {
		return nil, err
	}
	if err := a.app.Store.DeletePlaylist(q.ctx, id); err != nil {
		return nil, notFoundAs(err, "Playlist")
	}
	return newResponse(), nil
}
