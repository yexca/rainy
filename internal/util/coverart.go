package util

import (
	"strconv"
	"strings"
)

const (
	CoverKindAlbum    = "al"
	CoverKindArtist   = "ar"
	CoverKindTrack    = "tr"
	CoverKindPlaylist = "pl"
	CoverKindDisc     = "dc"
)

func CoverArtID(kind, id string, version int64) string {
	if id == "" {
		return ""
	}
	if version < 0 {
		version = 0
	}
	return kind + "-" + id + "_" + strconv.FormatInt(version, 36)
}

func ParseCoverArtID(s string) (kind, id string) {
	kind, id, _ = SplitCoverArtID(s)
	return kind, id
}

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

func DiscCoverArtID(albumID string, disc int, version int64) string {
	if albumID == "" || disc < 1 {
		return ""
	}
	return CoverArtID(CoverKindDisc, albumID+"-"+strconv.Itoa(disc), version)
}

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
