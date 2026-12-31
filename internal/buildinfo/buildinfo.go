// Package buildinfo holds the version, commit and build date: docs/architecture/backend.md#packages.
package buildinfo

import (
	"runtime"
	"runtime/debug"
)

var (
	// Set with -ldflags -X by the Makefile and the Dockerfile, which name these variables.
	Version   = "dev"
	Commit    = ""
	BuildDate = ""
)

func init() {
	if Commit != "" && BuildDate != "" {
		return
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return
	}
	var dirty bool
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			if Commit == "" {
				Commit = s.Value
				if len(Commit) > 12 {
					Commit = Commit[:12]
				}
			}
		case "vcs.time":
			if BuildDate == "" {
				BuildDate = s.Value
			}
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	if dirty && Commit != "" {
		Commit += "-dirty"
	}
}

func GoVersion() string { return runtime.Version() }

func String() string {
	s := "rainy " + Version
	extra := ""
	if Commit != "" {
		extra = Commit
	}
	if BuildDate != "" {
		if extra != "" {
			extra += ", "
		}
		extra += BuildDate
	}
	if extra != "" {
		s += " (" + extra + ")"
	}
	return s + " " + runtime.Version() + " " + runtime.GOOS + "/" + runtime.GOARCH
}
