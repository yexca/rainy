package scanner

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"rainy/internal/events"
)

// The "library" event of a scan says whether the index changed. Changes the status does not
// count (images, picture hashes, aggregates) count here, and a failed scan never claims that
// nothing changed.
func TestScanEventReasons(t *testing.T) {
	e := newEnv(t)
	scan := func(full bool) string {
		t.Helper()
		sub, cancel := e.bus.Subscribe()
		defer cancel()
		_ = e.sc.Run(e.ctx, Options{Full: full})
		var reasons []string
		for len(sub) > 0 {
			if ev := <-sub; ev.Type == events.TypeLibrary {
				reasons = append(reasons, ev.Data.(events.LibraryData).Reason)
			}
		}
		if len(reasons) != 1 {
			t.Fatalf("library events: %v, want one", reasons)
		}
		return reasons[0]
	}
	write := func(rel string) {
		t.Helper()
		if err := os.WriteFile(e.abs(rel), []byte("synthetic"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	remove := func(rel string) {
		t.Helper()
		if err := os.Remove(e.abs(rel)); err != nil {
			t.Fatal(err)
		}
	}
	const (
		album = "Synthetic Artist 4/Synthetic Album 4/"
		song  = album + "01 Synthetic Track 13"
		away  = "01 Synthetic Track 13.ogg"
	)
	parked := filepath.Join(t.TempDir(), away)

	if got := scan(false); got != events.ReasonScan {
		t.Fatalf("first scan: %q", got)
	}
	steps := []struct {
		name   string
		change func()
	}{
		{"folder cover added", func() { write(album + "cover.jpg") }},
		{"folder cover removed", func() { remove(album + "cover.jpg") }},
		{"disc art added", func() { write(album + "disc.png") }},
		{"artist image added", func() { write("Synthetic Artist 4/artist.png") }},
		{"lyrics file added", func() { write(song + ".lrc") }},
		{"cue sheet added", func() { write(song + ".cue") }},
		{"file touched", func() {
			later := time.Now().Add(time.Minute)
			if err := os.Chtimes(e.abs(song+".ogg"), later, later); err != nil {
				t.Fatal(err)
			}
		}},
		{"file gone", func() {
			if err := os.Rename(e.abs(song+".ogg"), parked); err != nil {
				t.Fatal(err)
			}
		}},
		{"file back", func() {
			if err := os.Rename(parked, e.abs(song+".ogg")); err != nil {
				t.Fatal(err)
			}
		}},
		{"picture hashes filled in", func() {
			if _, err := e.st.DB().W.ExecContext(e.ctx, `UPDATE tracks SET cover_hash = ''`); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, step := range steps {
		if got := scan(false); got != events.ReasonScanUnchanged {
			t.Fatalf("scan before %q without a change: %q", step.name, got)
		}
		step.change()
		if got := scan(false); got != events.ReasonScan {
			t.Errorf("%s: %q", step.name, got)
		}
	}
	if got := scan(false); got != events.ReasonScanUnchanged {
		t.Errorf("last scan without a change: %q", got)
	}
	// A full scan rebuilds the aggregates.
	if got := scan(true); got != events.ReasonScan {
		t.Errorf("full scan: %q", got)
	}
	if err := os.Rename(e.root, e.root+"-offline"); err != nil {
		t.Fatal(err)
	}
	if got := scan(false); got != events.ReasonScan || e.sc.Status().Phase != PhaseError {
		t.Errorf("failed scan: %q, phase %q", got, e.sc.Status().Phase)
	}
}
