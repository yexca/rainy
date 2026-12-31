package manage

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"rainy/internal/model"
	"rainy/internal/store"
)

func (s *Service) RelinkCandidates(ctx context.Context, userID, trackID string) ([]store.RelinkCandidate, error) {
	out, err := s.st.RelinkCandidates(ctx, strings.TrimSpace(trackID), userID)
	if err != nil {
		return nil, notFoundTrack(err)
	}
	return out, nil
}

func (s *Service) Relink(ctx context.Context, u *model.User, trackID, fileTrackID string) (*model.Track, error) {
	trackID, fileTrackID = strings.TrimSpace(trackID), strings.TrimSpace(fileTrackID)
	switch {
	case fileTrackID == "":
		return nil, fmt.Errorf("%w: fileTrackId is required", store.ErrInvalid)
	case trackID == fileTrackID:
		return nil, fmt.Errorf("%w: a track cannot take over its own file", store.ErrInvalid)
	}
	unlock, err := s.lock(ctx)
	if err != nil {
		return nil, err
	}
	defer unlock()
	ctx = context.WithoutCancel(ctx)
	keep, err := s.st.GetTrack(ctx, trackID, "")
	if err != nil {
		return nil, notFoundTrack(err)
	}
	from, err := s.st.GetTrack(ctx, fileTrackID, "")
	if err != nil {
		return nil, notFoundTrack(err)
	}
	if err := s.st.AdoptFile(ctx, keep.ID, from.ID); err != nil {
		return nil, err
	}
	if deleted, err := s.st.DeleteEmptyRemovedLibraries(ctx); err != nil {
		slog.Warn("manage: deleting empty removed libraries after a relink", "err", err)
	} else if len(deleted) > 0 {
		s.publish("libraries")
	}
	if _, err := s.sc.RescanFiles(ctx, from.LibraryID, []string{from.Path}); err != nil {
		slog.Warn("manage: rescanning a relinked file", "track", keep.ID, "err", err)
	}
	s.logEdit(ctx, u, "relink", keep.ID, from.Path, map[string]any{"from": from.ID, "oldPath": keep.Path, "oldLibraryId": keep.LibraryID})
	s.publish("relink")
	return s.st.GetTrack(ctx, keep.ID, u.ID)
}
