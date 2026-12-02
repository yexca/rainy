package subsonic

import (
	"testing"

	"rainy/internal/model"
)

// Clients get the measured loudness of a file without gain tags; tags are never mixed with it.
func TestReplayGainFallsBackToTheMeasuredLoudness(t *testing.T) {
	measured := model.Track{MeasuredGain: f64(-7.5), MeasuredPeak: f64(0.9)}
	if rg := replayGain(&measured); rg.TrackGain == nil || *rg.TrackGain != -7.5 || *rg.TrackPeak != 0.9 || rg.AlbumGain != nil {
		t.Errorf("untagged: %+v", rg)
	}
	track := measured
	track.RGTrackGain = f64(-3)
	if rg := replayGain(&track); *rg.TrackGain != -3 || rg.TrackPeak != nil {
		t.Errorf("track tag: %+v", rg)
	}
	album := measured
	album.RGAlbumGain = f64(-3)
	if rg := replayGain(&album); rg.TrackGain != nil || *rg.AlbumGain != -3 {
		t.Errorf("album tag: %+v", rg)
	}
}
