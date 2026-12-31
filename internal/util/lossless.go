package util

import "strings"

var losslessSuffixes = map[string]bool{
	"flac": true, "wav": true, "aif": true, "aiff": true, "ape": true, "wv": true,
	"alac": true, "dsf": true, "dff": true, "tta": true,
}

var (
	losslessCodecs = []string{"flac", "alac", "pcm", "wav", "aiff", "ape", "monkey", "wavpack", "tta", "dsd", "lossless"}
	lossyCodecs    = []string{"aac", "mp3", "mpeg", "vorbis", "opus", "speex", "musepack", "mpc", "wma", "asf", "mp4"}
)

func IsLossless(suffix, codec string, bitDepth int) bool {
	if losslessSuffixes[strings.ToLower(suffix)] {
		return true
	}
	codec = strings.ToLower(codec)
	for _, c := range losslessCodecs {
		if strings.Contains(codec, c) {
			return true
		}
	}
	for _, c := range lossyCodecs {
		if strings.Contains(codec, c) {
			return false
		}
	}
	return bitDepth > 0
}
