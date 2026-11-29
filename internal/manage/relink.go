package manage

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"rainy/internal/model"
	"rainy/internal/store"
)

// RelinkCandidates returns the live tracks whose file the missing track trackID could take
// over (store.RelinkCandidates): same title and a duration within two seconds, on its album
// first, then by its artist.
func (s *Service) RelinkCandidates(ctx context.Context, userID, trackID string) ([]store.RelinkCandidate, error) {
	out, err := s.st.RelinkCandidates(ctx, strings.TrimSpace(trackID), userID)
	if err != nil {
		return nil, notFoundTrack(err)
	}
	return out, nil
}

// Relink makes the missing track trackID take over the file of the live track fileTrackID
// (store.AdoptFile): the missing track keeps its id, its stars, ratings, plays, bookmarks,
// playlist entries and history, merged with those of fileTrackID, whose row goes away. It
// holds the library lock, rescans the file (covers), deletes a removed library it left
// without songs, writes a "relink" edit log entry and publishes a library event. Both tracks must be readable in ctx. The same id twice or no
// fileTrackID yields ErrInvalid, an unknown track ErrNotFound, and a source that is not
// missing or is in the trash, or a target whose file is missing, ErrConflict.
func (s *Service) Relink(ctx context.Context, u *model.User, trackID, fileTrackID string) (*model.Track, error) {
	trackID, fileTrackID = strings.TrimSpace(trackID), strings.TrimSpace(fileTrackID)
	switch {
	case fileTrackID == "":
		return nil, fmt.Errorf("%w: fileTrackId is required", store.ErrInvalid)
	case trackID == fileTrackID:
		return nil, fmt.Errorf("%w: a track cannot take over its own file", store.ErrInvalid)
	}
	keep, err := s.st.GetTrack(ctx, trackID, "")
	if err != nil {
		return nil, notFoundTrack(err)
	}
	from, err := s.st.GetTrack(ctx, fileTrackID, "")
	if err != nil {
		return nil, notFoundTrack(err)
	}
	unlock, err := s.lock(ctx)
	if err != nil {
		return nil, err
	}
	defer unlock()
	ctx = context.WithoutCancel(ctx)
	if err := s.st.AdoptFile(ctx, keep.ID, from.ID); err != nil {
		return nil, err
	}
	// The kept song may have been the last one a removed library held.
	if deleted, err := s.st.DeleteEmptyRemovedLibraries(ctx); err != nil {
		slog.Warn("manage: deleting empty removed libraries after a relink", "err", err)
	} else if len(deleted) > 0 {
		s.publish("libraries")
	}
	// The kept id now owns the file: a rescan settles its album grouping and covers.
	if _, err := s.sc.RescanFiles(ctx, from.LibraryID, []string{from.Path}); err != nil {
		slog.Warn("manage: rescanning a relinked file", "track", keep.ID, "err", err)
	}
	s.logEdit(ctx, u, "relink", keep.ID, from.Path, map[string]any{"from": from.ID, "oldPath": keep.Path, "oldLibraryId": keep.LibraryID})
	s.publish("relink")
	return s.st.GetTrack(ctx, keep.ID, u.ID)
}
