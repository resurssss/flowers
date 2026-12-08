package logger

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"bloomy.local/pkg/correlation"
)

func TestJSONLineHasRequiredFields(t *testing.T) {
	var buf bytes.Buffer
	log := New("order", &buf, slog.LevelInfo)
	log.InfoContext(correlation.WithID(context.Background(), "req-1"), "hello")

	var line map[string]any
	if err := json.Unmarshal(buf.Bytes(), &line); err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]string{"level": "INFO", "msg": "hello", "service": "order", "correlation_id": "req-1"} {
		if line[k] != want {
			t.Errorf("%s = %v, want %s", k, line[k], want)
		}
	}
	if line["time"] == nil {
		t.Error("no time")
	}
}
