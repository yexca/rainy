package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"rainy/internal/config"
)

// The operator finds the setup code in the log in either format, even when the log level
// would hide warnings.
func TestLogSetupCode(t *testing.T) {
	const code = "ABCD-EFGH-JKLM"
	for _, format := range []string{"text", "json"} {
		cfg := config.Default()
		cfg.LogFormat, cfg.LogLevel = format, "error"
		var buf bytes.Buffer
		logSetupCode(cfg, &buf, code)
		line := buf.String()
		if format == "json" {
			var rec map[string]any
			if err := json.Unmarshal([]byte(line), &rec); err != nil || rec["setupCode"] != code {
				t.Fatalf("json log %q: %v", line, err)
			}
			continue
		}
		if !strings.Contains(line, "setupCode="+code) {
			t.Fatalf("text log %q", line)
		}
	}
}
