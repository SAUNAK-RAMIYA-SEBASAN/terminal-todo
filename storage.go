package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/gofrs/flock"
)

var errAlreadyOpen = errors.New("the to-do app is already open in another window")

// store owns the tasks file. It is safe to use from several goroutines.
type store struct {
	path string
	lock *flock.Flock // keeps other copies of the app out

	mu      sync.Mutex // lets one save run at a time
	written int        // version of the last successful save
}

// tasksPath returns where tasks are stored, inside the user's config folder.
func tasksPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("find config folder: %w", err)
	}
	return filepath.Join(dir, "go-learn-todo", "tasks.json"), nil
}

// openStore locks the tasks file and then loads it. The lock comes first so
// the tasks can't change between loading and the first save.
func openStore(path string) (*store, []task, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, nil, fmt.Errorf("create tasks folder: %w", err)
	}

	// The operating system drops this lock if the app crashes.
	lock := flock.New(path + ".lock")
	locked, err := lock.TryLock()
	if err != nil {
		return nil, nil, fmt.Errorf("lock tasks: %w", err)
	}
	if !locked {
		return nil, nil, errAlreadyOpen
	}

	tasks, err := loadTasks(path)
	if err != nil {
		return nil, nil, errors.Join(err, lock.Unlock())
	}
	return &store{path: path, lock: lock}, tasks, nil
}

// close lets other copies of the app open the tasks.
func (s *store) close() error {
	return s.lock.Unlock()
}

// save writes the tasks to disk. Higher versions are newer, and a save that
// arrives late is skipped so it can't overwrite newer tasks.
func (s *store) save(version int, tasks []task) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if version <= s.written {
		return nil
	}
	if err := validate(tasks); err != nil {
		return err
	}
	data, err := json.MarshalIndent(tasks, "", "  ")
	if err != nil {
		return fmt.Errorf("encode tasks: %w", err)
	}
	if err := replaceFile(s.path, data); err != nil {
		return fmt.Errorf("save tasks: %w", err)
	}
	s.written = version
	return nil
}

// replaceFile swaps in new content in one step, so the file always holds
// either all of the old content or all of the new content.
func replaceFile(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := writeSynced(tmp, data); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// writeSynced writes a file and waits until the data is really on the disk.
func writeSynced(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}

// loadTasks reads the saved tasks. A missing file means there are none yet.
func loadTasks(path string) ([]task, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read tasks: %w", err)
	}

	var tasks []task
	if err := json.Unmarshal(data, &tasks); err != nil {
		return nil, fmt.Errorf("tasks file %s is damaged: %w", path, err)
	}
	if err := validate(tasks); err != nil {
		return nil, fmt.Errorf("tasks file %s is damaged: %w", path, err)
	}
	return tasks, nil
}

// validate checks the rules that saved tasks must always follow.
func validate(tasks []task) error {
	for i, t := range tasks {
		if strings.TrimSpace(t.Title) == "" {
			return fmt.Errorf("task %d has no title", i+1)
		}
	}
	return nil
}
