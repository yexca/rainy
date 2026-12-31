package model

import "testing"

// How long a song was heard and how it ended decide between a play, a skip and neither. A song of
// unknown length counts as a long one; a program episode is played but never skipped.
func TestPlayResult(t *testing.T) {
	for _, tc := range []struct {
		duration, listened float64
		end                string
		program            bool
		want               string
	}{
		// Half of the song, at most four minutes.
		{200, 100, "", false, PlayResultPlayed},
		{200, 99.9, PlayEndNext, false, PlayResultNone},
		{200, 100, PlayEndNext, false, PlayResultPlayed},
		{1000, 240, PlayEndOther, false, PlayResultPlayed},
		{1000, 239.9, PlayEndFinished, false, PlayResultNone},
		{0, 240, "", false, PlayResultPlayed},
		{0, 239, "", false, PlayResultNone},
		// Changed before half of the song, at most half a minute.
		{200, 29.9, PlayEndNext, false, PlayResultSkipped},
		{200, 0, PlayEndNext, false, PlayResultSkipped},
		{200, 30, PlayEndNext, false, PlayResultNone},
		{40, 19.9, PlayEndNext, false, PlayResultSkipped},
		{40, 20, PlayEndNext, false, PlayResultPlayed},
		{0, 29.9, PlayEndNext, false, PlayResultSkipped},
		// Only the listener's change is a skip.
		{200, 5, PlayEndOther, false, PlayResultNone},
		{200, 5, PlayEndFinished, false, PlayResultNone},
		{200, 5, "", false, PlayResultNone},
		{1800, 5, PlayEndNext, true, PlayResultNone},
		{1800, 240, PlayEndNext, true, PlayResultPlayed},
	} {
		if got := PlayResult(tc.duration, tc.listened, tc.end, tc.program); got != tc.want {
			t.Errorf("%v of %v s, end %q, program %v: %s, want %s", tc.listened, tc.duration, tc.end, tc.program, got, tc.want)
		}
	}
}
