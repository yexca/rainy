package backup

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	scheduledPrefix = "auto-"
	scheduledLayout = "20060102-150405"
	firstCheck      = 5 * time.Minute
)

var (
	scheduledName = regexp.MustCompile(`^auto-([0-9]{8}-[0-9]{6})$`)
	upgradeName   = regexp.MustCompile(`^auto-pre-[0-9]{4}-([0-9]{8}-[0-9]{6})$`)
	purgeName     = regexp.MustCompile(`^auto-pre-purge-([0-9]{8}-[0-9]{6})$`)
)

func reservedName(name string) bool {
	return len(name) >= len(scheduledPrefix) && strings.EqualFold(name[:len(scheduledPrefix)], scheduledPrefix)
}

type ScheduleOptions struct {
	DataDir  string
	Version  string
	Interval time.Duration
	Keep     int
}

func Schedule(ctx context.Context, opt ScheduleOptions) {
	if opt.Interval <= 0 {
		return
	}
	check := min(max(opt.Interval/4, time.Minute), time.Hour)
	timer := time.NewTimer(firstCheck)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		name, pruned, err := RunDue(ctx, opt.DataDir, opt.Version, opt.Interval, opt.Keep, time.Now())
		if name != "" {
			slog.Info("scheduled backup created", "name", name, "pruned", pruned)
		}
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Warn("scheduled backup", "err", err)
		}
		timer.Reset(check)
	}
}

func RunDue(ctx context.Context, dataDir, version string, interval time.Duration, keep int, now time.Time) (string, int, error) {
	snapshots, err := listKind(dataDir, scheduledName)
	if err != nil {
		return "", 0, err
	}
	for _, s := range snapshots {
		// A snapshot from the future (the clock was set back) counts within one interval only.
		if age := now.Sub(s.at); s.complete && age < interval && -age < interval {
			return "", 0, nil
		}
	}
	name := scheduledPrefix + now.UTC().Format(scheduledLayout)
	if _, err := create(ctx, dataDir, name, version); err != nil {
		return "", 0, fmt.Errorf("creating %s: %w", name, err)
	}
	pruned, err := Prune(dataDir, keep)
	if err != nil {
		err = fmt.Errorf("pruning scheduled backups: %w", err)
	}
	return name, pruned, err
}

func Prune(dataDir string, keep int) (int, error) {
	return prune(dataDir, scheduledName, keep)
}

func prune(dataDir string, kind *regexp.Regexp, keep int) (int, error) {
	snapshots, err := listKind(dataDir, kind)
	if err != nil {
		return 0, err
	}
	keep = max(keep, 1)
	kept, removed := 0, 0
	var errs []error
	for _, s := range snapshots {
		if s.complete && kept < keep {
			kept++
			continue
		}
		p, err := location(dataDir, s.name)
		if err == nil {
			err = os.RemoveAll(p)
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		removed++
	}
	return removed, errors.Join(errs...)
}

type automatic struct {
	name     string
	at       time.Time
	complete bool
}

func listKind(dataDir string, kind *regexp.Regexp) ([]automatic, error) {
	dir, err := safePath(dataDir, "backups")
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []automatic
	for _, e := range entries {
		m := kind.FindStringSubmatch(e.Name())
		if !e.IsDir() || m == nil {
			continue
		}
		at, err := time.ParseInLocation(scheduledLayout, m[1], time.UTC)
		if err != nil {
			continue
		}
		manifest, err := safePath(dataDir, "backups/"+e.Name()+"/manifest.json")
		if err != nil {
			return nil, err
		}
		info, err := os.Lstat(manifest)
		out = append(out, automatic{name: e.Name(), at: at, complete: err == nil && info.Mode().IsRegular()})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].at.Equal(out[j].at) {
			return out[i].at.After(out[j].at)
		}
		return out[i].name > out[j].name
	})
	return out, nil
}
