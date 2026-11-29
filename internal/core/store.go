package core

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/DeliciousBuding/didadesk/internal/domain"
)

type Store struct {
	dir     string
	cacheMu sync.Mutex
}

func DefaultDataDir() (string, error) {
	base, err := os.UserConfigDir()
	if runtime.GOOS == "windows" && os.Getenv("LOCALAPPDATA") != "" {
		base, err = os.Getenv("LOCALAPPDATA"), nil
	}
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "DidaDesk"), nil
}

func NewStore(dir string) (*Store, error) {
	var err error
	if dir == "" {
		dir, err = DefaultDataDir()
		if err != nil {
			return nil, clean(err)
		}
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return nil, clean(err)
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return nil, clean(err)
	}
	return &Store{dir: dir}, nil
}

func (s *Store) DataDir() string { return s.dir }

func (s *Store) read(name string, dst any) error {
	raw, err := os.ReadFile(filepath.Join(s.dir, name))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return clean(err)
	}
	if err = json.Unmarshal(raw, dst); err != nil {
		return clean(err)
	}
	return nil
}

func (s *Store) write(name string, value any) error {
	file, err := os.CreateTemp(s.dir, ".didadesk-*")
	if err != nil {
		return clean(err)
	}
	defer os.Remove(file.Name())
	if runtime.GOOS != "windows" {
		// CreateTemp starts at 0600 subject to umask. Set the final owner bits explicitly.
		err = file.Chmod(0600)
	}
	if err == nil {
		err = json.NewEncoder(file).Encode(value)
	}
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(file.Name(), filepath.Join(s.dir, name))
	}
	return clean(err)
}

func (s *Store) LoadSettings() (domain.Settings, error) {
	v := domain.DefaultSettings()
	err := s.read("settings.json", &v)
	return v, err
}

// Keep both backends' last successful syncs when a user switches modes. Only
// the normalized task data belongs on disk, never transient health or errors.
func (s *Store) cache() (map[string]domain.SyncResult, error) {
	var v map[string]domain.SyncResult
	err := s.read("cache.json", &v)
	if v == nil {
		v = make(map[string]domain.SyncResult)
	}
	return v, err
}

func (s *Store) saveCache(mode string, r domain.SyncResult) error {
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	v, err := s.cache()
	if err != nil {
		return err
	}
	v[mode] = r
	return s.write("cache.json", v)
}

func (s *Store) ClearCache() error {
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	err := os.Remove(filepath.Join(s.dir, "cache.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return clean(err)
}

// Close the returned file to release the OS lock; crashes release it as well.
func AcquireInstance(dir string) (*os.File, error) {
	s, err := NewStore(dir)
	if err != nil {
		return nil, err
	}
	f, err := lockFile(filepath.Join(s.dir, "instance.lock"))
	if err != nil {
		return nil, clean(err)
	}
	return f, nil
}
