// Package util holds helpers without internal dependencies: docs/architecture/contract.md §5.3.
package util

import (
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"
)

const base62 = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

const IDLength = 22

func NewID() string {
	var out [IDLength]byte
	var buf [64]byte
	n := 0
	for n < IDLength {
		if _, err := rand.Read(buf[:]); err != nil {
			panic("util.NewID: crypto/rand failed: " + err.Error())
		}
		for _, b := range buf {
			// Rejection sampling keeps the distribution uniform: 248 = 4*62.
			if b >= 248 {
				continue
			}
			out[n] = base62[b%62]
			n++
			if n == IDLength {
				break
			}
		}
	}
	return string(out[:])
}

func HashID(parts ...string) string {
	norm := make([]string, len(parts))
	for i, p := range parts {
		norm[i] = strings.ToLower(strings.TrimSpace(p))
	}
	sum := md5.Sum([]byte(strings.Join(norm, "\x00")))
	return hex.EncodeToString(sum[:])[:IDLength]
}

func AlbumID(albumArtist, name string) string { return HashID("album", albumArtist, name) }

func ArtistID(name string) string { return HashID("artist", name) }

func GenreID(name string) string { return HashID("genre", name) }

func NowMs() int64 { return time.Now().UnixMilli() }

func FromMs(ms int64) time.Time {
	if ms == 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms)
}

func RFC3339Ms(ms int64) string {
	if ms == 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}
