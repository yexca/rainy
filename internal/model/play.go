package model

const (
	PlayEndFinished = "finished"
	PlayEndNext     = "next"
	PlayEndOther    = "other"
)

const (
	PlayResultPlayed   = "played"
	PlayResultSkipped  = "skipped"
	PlayResultNone     = "none"
	PlayResultNotFound = "notFound"
)

const (
	playedSeconds = 240
	heardSeconds  = 30
)

type PlayReport struct {
	ID        string
	TrackID   string
	StartedAt int64
	Listened  float64
	End       string
	Origin    string
}

func ValidPlayEnd(end string) bool {
	return end == "" || end == PlayEndFinished || end == PlayEndNext || end == PlayEndOther
}

func ValidPlayOrigin(origin string) bool { return PlayOrigin(origin) == origin }

func halfUpTo(duration, seconds float64) float64 {
	if duration <= 0 {
		return seconds
	}
	return min(duration/2, seconds)
}

func Heard(duration, listened float64, end string) bool {
	return end == PlayEndFinished || listened >= halfUpTo(duration, heardSeconds)
}

func PlayResult(duration, listened float64, end string, program bool) string {
	switch {
	case listened >= halfUpTo(duration, playedSeconds):
		return PlayResultPlayed
	case end == PlayEndNext && !program && !Heard(duration, listened, end):
		return PlayResultSkipped
	}
	return PlayResultNone
}
