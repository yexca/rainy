package manage

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"syscall"

	"rainy/internal/util"
)

const ReadonlyMessage = "The music folder is read-only for Rainy, so files cannot be changed. " +
	"Mount the library volume read-write (for example \"/volume1/music:/data\" without \":ro\") " +
	"and make sure the container user can write it: set PUID/PGID in docker-compose.yml to the " +
	"user and group that own the music files on the NAS."

type ReadonlyError struct {
	Path string
	Err  error
}

func (e *ReadonlyError) Error() string {
	if e.Path != "" {
		return ReadonlyMessage + " (" + e.Path + ")"
	}
	return ReadonlyMessage
}

func (e *ReadonlyError) Unwrap() error { return e.Err }

func IsReadonly(err error) bool {
	if err == nil {
		return false
	}
	var re *ReadonlyError
	if errors.As(err, &re) {
		return true
	}
	return errors.Is(err, syscall.EROFS) || errors.Is(err, fs.ErrPermission) ||
		errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.EPERM)
}

func fsErr(rel string, err error) error {
	if err == nil {
		return nil
	}
	var re *ReadonlyError
	if errors.As(err, &re) {
		if re.Path == "" {
			re.Path = rel
		}
		return err
	}
	if IsReadonly(err) {
		return &ReadonlyError{Path: rel, Err: err}
	}
	return err
}

func errorText(err error) string {
	var re *ReadonlyError
	if errors.As(err, &re) {
		return re.Error()
	}
	if errors.Is(err, util.ErrUnsafePath) {
		return "invalid or unsafe path"
	}
	var pathErr *fs.PathError
	var linkErr *os.LinkError
	var sysErr *os.SyscallError
	if errors.As(err, &pathErr) || errors.As(err, &linkErr) || errors.As(err, &sysErr) {
		slog.Warn("manage: file operation failed", "err", err)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return "the file no longer exists"
		case errors.Is(err, syscall.ENOSPC):
			return "the server's disk is full"
		}
		return "a file operation failed on the server"
	}
	return err.Error()
}
