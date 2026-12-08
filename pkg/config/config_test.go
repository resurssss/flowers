package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoaderReportsAllProblemsAtOnce(t *testing.T) {
	t.Setenv("PORT_X", "abc")
	t.Setenv("WAIT_X", "3s")
	l := New()
	l.Required("DATABASE_URL_MISSING")
	l.Int("PORT_X", 1)
	if d := l.Duration("WAIT_X", time.Second); d != 3*time.Second {
		t.Fatalf("duration %v", d)
	}
	err := l.Err()
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL_MISSING") || !strings.Contains(err.Error(), "PORT_X") {
		t.Fatalf("err = %v", err)
	}
}

func TestDefaults(t *testing.T) {
	l := New()
	if l.String("NOPE_X", "d") != "d" || l.Int("NOPE_X", 7) != 7 || !l.Bool("NOPE_X", true) || l.Err() != nil {
		t.Fatal("defaults broken")
	}
}
