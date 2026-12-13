// Package state persists the bot's data across restarts in its mounted volume.
package state

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

type Store struct {
	dir         string
	whitelistMu sync.Mutex
}

func New(dir string) *Store {
	return &Store{dir: dir}
}

type Session struct {
	Reminded                               bool
	Stack, Instance, Game, Launcher, Guild string
	Started                                time.Time
}

func (s *Store) LoadSession() (*Session, error) {
	var rec Session
	if err := s.readJSON("reminder.json", &rec); err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	return &rec, nil
}

func (s *Store) SaveSession(rec Session) error {
	return s.writeJSON("reminder.json", rec)
}

func (s *Store) ClearSession() error {
	err := os.Remove(filepath.Join(s.dir, "reminder.json"))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func (s *Store) Whitelist() ([]string, error) {
	var ids []string
	err := s.readJSON("whitelist.json", &ids)
	if os.IsNotExist(err) {
		return nil, nil
	}
	return ids, err
}

// AddUser serializes read-modify-write operations independently of game changes.
func (s *Store) AddUser(id string) (added bool, err error) {
	s.whitelistMu.Lock()
	defer s.whitelistMu.Unlock()
	ids, err := s.Whitelist()
	if err != nil || slices.Contains(ids, id) {
		return false, err
	}
	if err := s.writeJSON("whitelist.json", append(ids, id)); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Store) MessageID(channel string) (string, error) {
	data, err := os.ReadFile(filepath.Join(s.dir, "status-"+channel+".id"))
	if os.IsNotExist(err) {
		return "", nil
	}
	return strings.TrimSpace(string(data)), err
}

func (s *Store) SaveMessageID(channel, id string) error {
	return s.write("status-"+channel+".id", []byte(id))
}

func (s *Store) readJSON(name string, dest any) error {
	data, err := os.ReadFile(filepath.Join(s.dir, name))
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dest)
}

func (s *Store) writeJSON(name string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return s.write(name, data)
}

// Replace files atomically so readers never observe a partial update.
func (s *Store) write(name string, data []byte) error {
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		return err
	}
	path := filepath.Join(s.dir, name)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
