package subsonic

import (
	"errors"
	"log/slog"
	"strconv"
	"strings"

	"rainy/internal/events"
	"rainy/internal/model"
	"rainy/internal/nowplaying"
	"rainy/internal/store"
	"rainy/internal/util"
)

const (
	maxStarIDs     = 500
	maxScrobbleIDs = 1000
)

// starTargets groups the star/unstar ids by item type: "id" may be a song, album or
// artist id; "albumId" and "artistId" are typed. Unknown ids yield error 70.
func (a *API) starTargets(q *request) (map[string][]string, error) {
	ids, albumIDs, artistIDs := q.strs("id"), q.strs("albumId"), q.strs("artistId")
	if len(ids)+len(albumIDs)+len(artistIDs) > maxStarIDs {
		return nil, newError(codeGeneric, "Too many ids (maximum %d)", maxStarIDs)
	}
	targets := map[string][]string{}
	for _, id := range ids {
		kind, err := a.itemKind(q.ctx, id)
		if err != nil {
			return nil, notFoundAs(err, "Item "+id)
		}
		targets[kind] = append(targets[kind], id)
	}
	for want, list := range map[string][]string{kindAlbum: albumIDs, kindArtist: artistIDs} {
		for _, id := range list {
			if kind, err := a.itemKind(q.ctx, id); err != nil || kind != want {
				return nil, errNotFound("Item " + id)
			}
			targets[want] = append(targets[want], id)
		}
	}
	n := 0
	for _, ids := range targets {
		n += len(ids)
	}
	if n == 0 {
		return nil, errMissing("id, albumId or artistId")
	}
	return targets, nil
}

func (a *API) setStarred(q *request, starred bool) (*Response, error) {
	targets, err := a.starTargets(q)
	if err != nil {
		return nil, err
	}
	for kind, ids := range targets {
		if len(ids) == 0 {
			continue
		}
		if err := a.app.Store.SetStarred(q.ctx, q.user.ID, kind, ids, starred); err != nil {
			return nil, err
		}
		if kind == kindTrack {
			a.app.Scrobble.Loved(q.user.ID, ids, starred)
		}
	}
	return newResponse(), nil
}

func (a *API) star(q *request) (*Response, error)   { return a.setStarred(q, true) }
func (a *API) unstar(q *request) (*Response, error) { return a.setStarred(q, false) }

// setRating rates a song, album or artist 1–5; 0 removes the rating.
func (a *API) setRating(q *request) (*Response, error) {
	id, err := q.requiredStr("id")
	if err != nil {
		return nil, err
	}
	if !q.has("rating") {
		return nil, errMissing("rating")
	}
	rating, err := q.intParam("rating", 0)
	if err != nil {
		return nil, err
	}
	if rating < 0 || rating > 5 {
		return nil, newError(codeGeneric, "Rating must be between 0 and 5")
	}
	kind, err := a.itemKind(q.ctx, id)
	if err != nil {
		return nil, notFoundAs(err, "Item")
	}
	if err := a.app.Store.SetRating(q.ctx, q.user.ID, kind, id, rating); err != nil {
		return nil, err
	}
	return newResponse(), nil
}

// scrobblePlay is one play of a scrobble submission.
type scrobblePlay struct {
	id string
	at int64 // unix ms
}

// scrobblePlays pairs the raw id and time values by position: a blank id is dropped with
// its time, a blank or absent time means now, and a time in the future becomes now. Every
// time is checked before anything is recorded, so a bad value fails the whole batch.
func scrobblePlays(rawIDs, rawTimes []string, now int64) ([]scrobblePlay, error) {
	plays := make([]scrobblePlay, 0, len(rawIDs))
	for i, raw := range rawIDs {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		at := now
		if i < len(rawTimes) {
			if v := strings.TrimSpace(rawTimes[i]); v != "" {
				ms, err := strconv.ParseInt(v, 10, 64)
				if err != nil || ms <= 0 {
					return nil, newError(codeGeneric, "Invalid value for parameter time: %q", v)
				}
				at = min(ms, now)
			}
		}
		plays = append(plays, scrobblePlay{id: id, at: at})
	}
	return plays, nil
}

// maxSkippedLogged bounds the ids a scrobble log line names.
const maxSkippedLogged = 5

// scrobble registers plays (submission=true, the default; optional time[] in ms, paired
// with id[] by position) or "now playing" notifications (submission=false).
//
// A submission is safe to retry: songs that are unknown, purged or outside the user's
// libraries are skipped (and logged) and the others recorded, so an offline client's
// backlog that names a deleted song is answered ok rather than re-sent with the plays
// already counted.
func (a *API) scrobble(q *request) (*Response, error) {
	ids := q.strs("id")
	if len(ids) == 0 {
		return nil, errMissing("id")
	}
	submission, err := q.boolParam("submission", true)
	if err != nil {
		return nil, err
	}
	// Each submitted play is its own write; the cap leaves room for a client's offline
	// backlog while keeping one request from monopolising the database writer.
	if submission && len(ids) > maxScrobbleIDs {
		return nil, newError(codeGeneric, "Too many ids to scrobble (maximum %d)", maxScrobbleIDs)
	}
	if !submission {
		id := ids[len(ids)-1]
		if _, err := a.app.Store.GetTrack(q.ctx, id, ""); err != nil {
			return nil, notFoundAs(err, "Song")
		}
		a.app.NowPlaying.Set(nowplaying.Entry{UserID: q.user.ID, Username: q.user.Username, TrackID: id, Player: q.client})
		a.app.Bus.Publish(events.Event{Type: events.TypeNowPlaying, Data: a.app.NowPlaying.List()})
		a.app.Scrobble.NowPlaying(q.user.ID, id)
		return newResponse(), nil
	}
	plays, err := scrobblePlays(q.params["id"], q.params["time"], util.NowMs())
	if err != nil {
		return nil, err
	}
	var skipped []string
	for _, p := range plays {
		err := a.app.Scrobble.Played(q.ctx, q.user.ID, p.id, p.at, q.client, model.PlayOriginUnknown)
		if errors.Is(err, store.ErrNotFound) {
			skipped = append(skipped, p.id)
			continue
		}
		if err != nil {
			return nil, err
		}
	}
	if len(skipped) > 0 {
		slog.Info("subsonic: scrobble skipped songs that are unknown or outside the user's libraries",
			"user", q.user.ID, "skipped", len(skipped), "ids", skipped[:min(len(skipped), maxSkippedLogged)])
	}
	return newResponse(), nil
}
