package util

import (
	"strconv"
	"strings"
)

// Cover-art id kinds.
const (
	CoverKindAlbum    = "al"
	CoverKindArtist   = "ar"
	CoverKindTrack    = "tr"
	CoverKindPlaylist = "pl"
	CoverKindDisc     = "dc" // id "<album id>-<disc number>" (DiscCoverArtID)
)

// CoverArtID builds "<kind>-<id>_<base36(version)>", e.g. CoverArtID("al", "abc", 1700000000000).
// The version (usually an updated_at in ms) busts HTTP and disk caches when the art changes.
func CoverArtID(kind, id string, version int64) string {
	if id == "" {
		return ""
	}
	if version < 0 {
		version = 0
	}
	return kind + "-" + id + "_" + strconv.FormatInt(version, 36)
}

// ParseCoverArtID extracts kind and id from a cover-art id. It is tolerant: a missing or
// unknown prefix yields kind "" (the id may then be any kind), and a "_<version>" suffix is
// stripped when present.
func ParseCoverArtID(s string) (kind, id string) {
	kind, id, _ = SplitCoverArtID(s)
	return kind, id
}

// SplitCoverArtID is ParseCoverArtID that also returns the version suffix ("" if absent).
func SplitCoverArtID(s string) (kind, id, version string) {
	s = strings.TrimSpace(s)
	if len(s) > 3 && s[2] == '-' {
		switch k := s[:2]; k {
		case CoverKindAlbum, CoverKindArtist, CoverKindTrack, CoverKindPlaylist, CoverKindDisc:
			kind, s = k, s[3:]
		}
	}
	if i := strings.LastIndexByte(s, '_'); i > 0 {
		s, version = s[:i], s[i+1:]
	}
	return kind, s, version
}

// DiscCoverArtID is the cover-art id of an album's disc art: "dc-<albumID>-<disc>_<version>",
// versioned like the album's own cover.
func DiscCoverArtID(albumID string, disc int, version int64) string {
	if albumID == "" || disc < 1 {
		return ""
	}
	return CoverArtID(CoverKindDisc, albumID+"-"+strconv.Itoa(disc), version)
}

// ParseDiscID splits the id part of a disc cover-art id ("<albumID>-<disc>") into the album
// id and the disc number; ok is false when it is malformed.
func ParseDiscID(id string) (albumID string, disc int, ok bool) {
	i := strings.LastIndexByte(id, '-')
	if i <= 0 {
		return "", 0, false
	}
	n, err := strconv.Atoi(id[i+1:])
	if err != nil || n < 1 || strconv.Itoa(n) != id[i+1:] {
		return "", 0, false
	}
	return id[:i], n, true
}
