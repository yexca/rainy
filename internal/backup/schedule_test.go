package backup

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func snapshotNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(dir, "backups"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestRunDueCreatesVerifiableSnapshotsAndKeepsTheNewest(t *testing.T) {
	dir, _ := fixture(t)
	if _, err := Create(t.Context(), dir, "example-manual", "test"); err != nil {
		t.Fatal(err)
	}
	// Left behind by an interrupted scheduled run: no manifest.
	if err := os.MkdirAll(filepath.Join(dir, "backups", "auto-20000101-000000"), 0o700); err != nil {
		t.Fatal(err)
	}
	start := time.Date(2030, 1, 1, 3, 0, 0, 0, time.UTC)
	day := 24 * time.Hour

	name, _, err := RunDue(t.Context(), dir, "test", day, 2, start)
	if err != nil || name != "auto-20300101-030000" {
		t.Fatalf("first snapshot %q: %v", name, err)
	}
	if _, err := Verify(t.Context(), dir, name); err != nil {
		t.Fatalf("scheduled snapshot does not verify: %v", err)
	}
	if name, _, err := RunDue(t.Context(), dir, "test", day, 2, start.Add(23*time.Hour)); err != nil || name != "" {
		t.Fatalf("snapshot taken before the interval passed: %q %v", name, err)
	}
	for i := 1; i <= 2; i++ {
		if name, _, err := RunDue(t.Context(), dir, "test", day, 2, start.Add(time.Duration(i)*day)); err != nil || name == "" {
			t.Fatalf("due snapshot %d not taken: %v", i, err)
		}
	}
	want := []string{"auto-20300102-030000", "auto-20300103-030000", "example-manual"}
	if got := snapshotNames(t, dir); !slices.Equal(got, want) {
		t.Fatalf("after pruning: %v, want %v", got, want)
	}
}

func TestRunDueRecoversFromAClockMovedBack(t *testing.T) {
	dir, _ := fixture(t)
	day := 24 * time.Hour
	future := time.Date(2030, 6, 1, 0, 0, 0, 0, time.UTC)
	if name, _, err := RunDue(t.Context(), dir, "test", day, 7, future); err != nil || name == "" {
		t.Fatalf("first snapshot: %q %v", name, err)
	}
	if name, _, err := RunDue(t.Context(), dir, "test", day, 7, future.Add(-time.Hour)); err != nil || name != "" {
		t.Fatalf("snapshot within one interval of the newest: %q %v", name, err)
	}
	past := future.Add(-30 * day)
	if name, _, err := RunDue(t.Context(), dir, "test", day, 7, past); err != nil || name == "" {
		t.Fatalf("a snapshot from the future blocked scheduling: %q %v", name, err)
	}
	if name, _, err := RunDue(t.Context(), dir, "test", day, 7, past.Add(time.Hour)); err != nil || name != "" {
		t.Fatalf("snapshot repeated after the clock moved back: %q %v", name, err)
	}
}

func TestScheduledNamesAreReserved(t *testing.T) {
	dir, _ := fixture(t)
	for _, name := range []string{"auto-20300101-000000", "AUTO-example", "Auto-"} {
		if _, err := Create(t.Context(), dir, name, "test"); err == nil {
			t.Errorf("accepted reserved name %q", name)
		}
	}
	if _, err := Create(t.Context(), dir, "autumn", "test"); err != nil {
		t.Fatalf("rejected an unreserved name: %v", err)
	}
}

func TestScheduleStopsWhenDisabledOrCanceled(t *testing.T) {
	dir, _ := fixture(t)
	Schedule(t.Context(), ScheduleOptions{DataDir: dir, Interval: 0})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		Schedule(ctx, ScheduleOptions{DataDir: dir, Version: "test", Interval: time.Hour, Keep: 1})
	}()
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Schedule did not stop")
	}
	if _, err := os.Stat(filepath.Join(dir, "backups")); !os.IsNotExist(err) {
		t.Fatal("snapshot taken before the first check")
	}
}
