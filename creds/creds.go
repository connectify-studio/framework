// Package creds manages a connector's credentials: a flat key/value store
// persisted to credentials.json, with an interactive prompt for missing values
// and an environment-variable fallback for non-interactive use.
package creds

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"
)

// Field describes a single credential a connector needs.
type Field struct {
	// Key is the storage key, e.g. "api_key". Lowercase snake_case.
	Key string
	// Prompt is the human-facing label shown when asking for the value.
	// Defaults to Key if empty.
	Prompt string
	// Secret hides input while typing and omits the value from logs.
	Secret bool
}

// Spec is the set of credential fields a connector declares.
type Spec struct {
	Fields []Field
}

func (s Spec) field(key string) (Field, bool) {
	for _, f := range s.Fields {
		if f.Key == key {
			return f, true
		}
	}
	return Field{}, false
}

// Store is a credentials.json-backed key/value store for one connector.
type Store struct {
	name   string // connector name, used to derive env var names
	path   string // path to credentials.json
	spec   Spec
	values map[string]string

	// in/out/err are injectable for testing; default to the process streams.
	in  *os.File
	out io.Writer
}

// Open loads the credential store for connector name from path. A missing file
// is treated as an empty store (created lazily on first Set/prompt).
func Open(name, path string, spec Spec) (*Store, error) {
	s := &Store{
		name:   name,
		path:   path,
		spec:   spec,
		values: map[string]string{},
		in:     os.Stdin,
		out:    os.Stderr,
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, err
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &s.values); err != nil {
			return nil, fmt.Errorf("parsing %s: %w", path, err)
		}
	}
	return s, nil
}

// envKey maps a connector + field key to its environment variable name, e.g.
// connector "namecheap" + key "api_key" -> "CS_NAMECHEAP_API_KEY".
func envKey(name, key string) string {
	return "CS_" + strings.ToUpper(name) + "_" + strings.ToUpper(key)
}

// Get returns a stored or env-provided value and whether it was found. The
// environment variable takes precedence over the stored file.
func (s *Store) Get(key string) (string, bool) {
	if v := os.Getenv(envKey(s.name, key)); v != "" {
		return v, true
	}
	v, ok := s.values[key]
	return v, ok
}

// Set stores a value and persists the file with 0600 permissions.
func (s *Store) Set(key, value string) error {
	s.values[key] = value
	return s.save()
}

// List returns the stored keys with secret values masked, for display.
func (s *Store) List() map[string]string {
	out := map[string]string{}
	for k, v := range s.values {
		if f, ok := s.spec.field(k); ok && f.Secret {
			out[k] = mask(v)
		} else {
			out[k] = v
		}
	}
	return out
}

// Require returns the value for key, prompting interactively if it is missing
// and stdin is a terminal. The prompted value is persisted. If the value is
// absent and input is non-interactive, it returns an actionable error naming
// the env var and config command the user can use instead.
func (s *Store) Require(key string) (string, error) {
	if v, ok := s.Get(key); ok {
		return v, nil
	}
	f, ok := s.spec.field(key)
	if !ok {
		return "", fmt.Errorf("unknown credential %q", key)
	}
	if !term.IsTerminal(int(s.in.Fd())) {
		return "", fmt.Errorf(
			"missing credential %q: set %s or run `cs-%s config set %s <value>`",
			key, envKey(s.name, key), s.name, key)
	}
	v, err := s.prompt(f)
	if err != nil {
		return "", err
	}
	v = strings.TrimSpace(v)
	if v == "" {
		return "", fmt.Errorf("no value entered for %q", key)
	}
	if err := s.Set(key, v); err != nil {
		return "", err
	}
	return v, nil
}

func (s *Store) prompt(f Field) (string, error) {
	label := f.Prompt
	if label == "" {
		label = f.Key
	}
	fmt.Fprintf(s.out, "%s: ", label)
	if f.Secret {
		b, err := term.ReadPassword(int(s.in.Fd()))
		fmt.Fprintln(s.out)
		return string(b), err
	}
	line, err := bufio.NewReader(s.in).ReadString('\n')
	if err != nil && err != io.EOF {
		return "", err
	}
	return line, nil
}

func (s *Store) save() error {
	data, err := json.MarshalIndent(s.values, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, data, 0o600)
}

func mask(v string) string {
	if len(v) <= 4 {
		return strings.Repeat("*", len(v))
	}
	return strings.Repeat("*", len(v)-4) + v[len(v)-4:]
}
