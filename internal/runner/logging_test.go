package runner

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"
)

func TestCloudLoggingFields(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{ReplaceAttr: cloudLogging}))
	log.Warn("dropped hits", "dropped", 1)

	var got map[string]any
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["severity"] != "WARNING" || got["message"] != "dropped hits" || got["dropped"] != float64(1) {
		t.Fatalf("로그 = %s", buf.String())
	}
	if _, ok := got["level"]; ok {
		t.Fatalf("level 이 남았다: %s", buf.String())
	}
}
