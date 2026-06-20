// Package state provides a small JSON key/value store for connector state
// (cursors, cached IDs, timestamps) persisted to state.json.
package state

import (
	"encoding/json"
	"os"
)

// Store is a state.json-backed string key/value store.
type Store struct {
	path   string
	values map[string]string
}

// Open loads the state store from path. A missing file yields an empty store.
func Open(path string) (*Store, error) {
	s := &Store{path: path, values: map[string]string{}}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, err
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &s.values); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// Get returns the value for key and whether it was present.
func (s *Store) Get(key string) (string, bool) {
	v, ok := s.values[key]
	return v, ok
}

// Set stores a value and persists the file with 0600 permissions.
func (s *Store) Set(key, value string) error {
	s.values[key] = value
	return s.save()
}

// Delete removes a key and persists the file.
func (s *Store) Delete(key string) error {
	delete(s.values, key)
	return s.save()
}

func (s *Store) save() error {
	data, err := json.MarshalIndent(s.values, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, data, 0o600)
}
