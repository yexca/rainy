// Package lxmusic searches lx-music's catalogues and runs its source scripts: docs/architecture/contract.md §5.15.
package lxmusic

import (
	"errors"
	"slices"
)

var (
	ErrInvalid     = errors.New("invalid request")
	ErrNotFound    = errors.New("not found")
	ErrUpstream    = errors.New("online request failed")
	ErrUnavailable = errors.New("no music source can provide this song")
	ErrScript      = errors.New("source script failed")
	ErrBlocked     = errors.New("address not allowed")
	ErrClosed      = errors.New("music sources are shut down")
)

const (
	Kuwo    = "kw"
	Kugou   = "kg"
	QQ      = "tx"
	NetEase = "wy"
	Migu    = "mg"
)

var Platforms = []string{Kuwo, Kugou, QQ, NetEase, Migu}

func ValidPlatform(id string) bool { return slices.Contains(Platforms, id) }

var Qualities = []string{"128k", "320k", "flac", "flac24bit"}

func ValidQuality(q string) bool { return slices.Contains(Qualities, q) }

func qualityRank(q string) int { return slices.Index(Qualities, q) }
