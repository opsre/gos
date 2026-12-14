package execution

import (
	e "gos/internal/domain/execution"
	"strings"
	"testing"
)

func TestLogs(t *testing.T) {
	r := request("jenkins").Reference("build:1", "7")
	raw := strings.Repeat("ok\n", 99) + "-----BEGIN PRIVATE KEY-----\nprotected\n-----END PRIVATE KEY-----\ntoken=protected\nunfinished"
	p, err := page(r, e.Cursor{}, raw)
	if err != nil || !p.More || len(p.Lines) != 100 {
		t.Fatal(err)
	}
	tail, err := page(r, p.Next, raw+"\n")
	if err != nil || strings.Join(tail.Lines, ",") != "[REDACTED],[REDACTED],[REDACTED],unfinished" {
		t.Fatal(err, tail)
	}
	if _, err := page(r, p.Next, "different\n"+raw); err == nil {
		t.Fatal("rotated")
	}
	r.Attempt = "other"
	if _, err := page(r, p.Next, raw); err == nil {
		t.Fatal("cross attempt")
	}
}
