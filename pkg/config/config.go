// Package config reads service settings from environment variables.
//
// Every setting comes from the environment (see .env.example in the repo root).
// Required settings are collected, so a service reports all missing variables at
// once instead of failing on the first one.
package config

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Loader reads variables and remembers which required ones were missing or malformed.
type Loader struct {
	problems []string
}

func New() *Loader { return &Loader{} }

// String returns the variable or def when it is not set.
func (l *Loader) String(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

// Required returns the variable; a missing or empty one is reported by Err.
func (l *Loader) Required(key string) string {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		l.problems = append(l.problems, key+" is required")
		return ""
	}
	return v
}

func (l *Loader) Int(key string, def int) int {
	v := l.String(key, "")
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		l.problems = append(l.problems, fmt.Sprintf("%s must be an integer, got %q", key, v))
		return def
	}
	return n
}

// Duration parses values like "2s" or "500ms".
func (l *Loader) Duration(key string, def time.Duration) time.Duration {
	v := l.String(key, "")
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		l.problems = append(l.problems, fmt.Sprintf("%s must be a duration like 2s, got %q", key, v))
		return def
	}
	return d
}

func (l *Loader) Bool(key string, def bool) bool {
	v := strings.ToLower(l.String(key, ""))
	switch v {
	case "":
		return def
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	}
	l.problems = append(l.problems, fmt.Sprintf("%s must be true or false, got %q", key, v))
	return def
}

// Err returns nil when every variable was fine, otherwise one error listing all problems.
func (l *Loader) Err() error {
	if len(l.problems) == 0 {
		return nil
	}
	sort.Strings(l.problems)
	return errors.New("invalid configuration: " + strings.Join(l.problems, "; "))
}
