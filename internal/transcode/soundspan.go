package transcode

import (
	"bytes"
	"math"
	"strconv"

	"rainy/internal/model"
)

const (
	// ebur128 reports the momentary loudness every 100 ms, over the 400 ms that end there.
	frameSeconds    = 0.1
	momentaryFrames = 4

	silenceDrop = 40
	edgeSeconds = 10
	levelDrop   = 10
)

const momentaryKey = "lavfi.r128.M"

type momentary struct {
	line   []byte
	values []float32
}

func (m *momentary) Write(p []byte) (int, error) {
	n := len(p)
	for {
		i := bytes.IndexByte(p, '\n')
		if i < 0 {
			m.line = append(m.line, p...)
			return n, nil
		}
		m.line = append(m.line, p[:i]...)
		if v, ok := bytes.CutPrefix(bytes.TrimSpace(m.line), []byte(momentaryKey+"=")); ok {
			f, err := strconv.ParseFloat(string(v), 32)
			if err != nil || math.IsNaN(f) {
				f = math.Inf(-1)
			}
			m.values = append(m.values, float32(f))
		}
		m.line = m.line[:0]
		p = p[i+1:]
	}
}

func soundSpan(values []float32, integrated float64) model.SoundSpan {
	silence := float32(max(integrated-silenceDrop, SilenceLUFS))
	first, last := firstAbove(values, silence), lastAbove(values, silence)
	if first < 0 {
		end := seconds(len(values))
		return model.SoundSpan{Start: end, Rise: end, Fall: end, End: end}
	}
	const edge = int(edgeSeconds / frameSeconds)
	opening := values[first:min(first+edge, last+1)]
	closing := values[max(last+1-edge, first) : last+1]
	rise := first + firstAbove(opening, loudest(opening)-levelDrop)
	fall := last + 1 - len(closing) + lastAbove(closing, loudest(closing)-levelDrop)
	span := model.SoundSpan{Start: startOf(first), Rise: startOf(rise), Fall: endOf(fall, len(values)), End: endOf(last, len(values))}
	// Sound shorter than the window seems to end before it starts.
	span.End = max(span.End, span.Rise)
	span.Fall = min(max(span.Fall, span.Rise), span.End)
	return span
}

// ebur128 reports silence until the first 400 ms are complete, so sound found there may start at once.
func startOf(i int) float64 {
	if i < momentaryFrames {
		return 0
	}
	return seconds(i)
}

// The momentary loudness covers the frames before it too, so it falls that much later than the sound;
// at the end of the file nothing tells the two apart.
func endOf(i, frames int) float64 {
	if i == frames-1 {
		return seconds(frames)
	}
	return seconds(max(i+2-momentaryFrames, 0))
}

func seconds(frames int) float64 { return math.Round(float64(frames)*frameSeconds*100) / 100 }

func firstAbove(values []float32, level float32) int {
	for i, v := range values {
		if v > level {
			return i
		}
	}
	return -1
}

func lastAbove(values []float32, level float32) int {
	for i := len(values) - 1; i >= 0; i-- {
		if values[i] > level {
			return i
		}
	}
	return -1
}

func loudest(values []float32) float32 {
	level := float32(math.Inf(-1))
	for _, v := range values {
		level = max(level, v)
	}
	return level
}
