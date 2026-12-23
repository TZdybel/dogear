// Package snapshot copies the database once a day and keeps the last copies
// in the data folder. They help when someone deletes or overwrites something;
// against a broken disk only backups on another machine do.
package snapshot

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"
)

// Keep is how many daily copies stay.
const Keep = 7

// beforeUpdate is the name of the copy from before the last update that changed
// the database. It is none of the daily ones.
const beforeUpdate = "before-update.db"

var names = regexp.MustCompile(`^dogear-\d{4}-\d{2}-\d{2}\.db$`)

// Store makes a copy of itself.
type Store interface {
	Snapshot(ctx context.Context, path string) error
}

// Folder holds the copies.
type Folder struct {
	dir   string
	store Store
}

// Open opens the folder and creates it if needed.
func Open(dir string, store Store) (*Folder, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("creating snapshots folder: %w", err)
	}
	return &Folder{dir: dir, store: store}, nil
}

// Daily makes the copy of the day now is in, if it is not there yet, and
// deletes the oldest ones. made is false if there was nothing to do.
func (f *Folder) Daily(ctx context.Context, now time.Time) (made bool, err error) {
	name := "dogear-" + now.Format(time.DateOnly) + ".db"
	if _, err := os.Stat(filepath.Join(f.dir, name)); err == nil {
		return false, nil
	}
	if err := f.write(ctx, name); err != nil {
		return false, err
	}
	all, err := f.all()
	if err != nil {
		return true, err
	}
	for _, name := range all[:max(0, len(all)-Keep)] {
		if err := os.Remove(filepath.Join(f.dir, name)); err != nil {
			return true, err
		}
	}
	return true, nil
}

// BeforeUpdate makes a copy that replaces the one from the update before.
func (f *Folder) BeforeUpdate(ctx context.Context) error {
	if err := f.write(ctx, beforeUpdate); err != nil {
		return fmt.Errorf("copying the database before the update, so nothing was changed: %w", err)
	}
	return nil
}

// write makes a copy with this name.
func (f *Folder) write(ctx context.Context, name string) error {
	// Under another name until it is whole, so that a copy that was cut off
	// never counts, and never pushes out a good one.
	part := filepath.Join(f.dir, "unfinished.tmp")
	if err := os.RemoveAll(part); err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(part) }()
	if err := f.store.Snapshot(ctx, part); err != nil {
		return err
	}
	if err := os.Chmod(part, 0o600); err != nil {
		return err
	}
	if err := sync(part); err != nil {
		return err
	}
	return os.Rename(part, filepath.Join(f.dir, name))
}

func sync(path string) error {
	file, err := os.OpenFile(path, os.O_RDWR, 0) //nolint:gosec // our own file
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	return file.Sync()
}

// all returns the names of the copies, oldest first.
func (f *Folder) all() ([]string, error) {
	entries, err := os.ReadDir(f.dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if names.MatchString(e.Name()) {
			out = append(out, e.Name())
		}
	}
	slices.Sort(out)
	return out, nil
}

// Last returns when the newest copy was made, or zero if there is none.
func (f *Folder) Last() time.Time {
	all, err := f.all()
	if err != nil || len(all) == 0 {
		return time.Time{}
	}
	info, err := os.Stat(filepath.Join(f.dir, all[len(all)-1]))
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}
