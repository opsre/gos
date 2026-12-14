package execution

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	e "gos/internal/domain/execution"
	"gos/internal/support/logfilter"
)

// Re-read a bounded prefix so multiline credentials are always redacted
// before pagination. Do not advance past an incomplete final line.
func (j *Jenkins) Logs(ctx context.Context, r e.Reference, cursor e.Cursor) (e.Page, error) {
	id, ok := strings.CutPrefix(r.ID, "build:")
	job := j.jobs[r.Operation]
	if !ok || !number.MatchString(id) || !number.MatchString(r.Revision) || job == "" {
		return e.Page{}, e.ErrReference
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, j.endpoint(job+"/"+id+"/consoleText"), nil)
	if err != nil {
		return e.Page{}, e.ErrReference
	}
	resp, err := j.client.Do(req)
	if err != nil {
		return e.Page{}, e.ErrUnavailable
	}
	defer resp.Body.Close()
	const limit = 4 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if resp.StatusCode != 200 || err != nil || len(raw) > limit {
		return e.Page{}, e.ErrUnavailable
	}
	return page(r, cursor, string(raw))
}
func page(r e.Reference, cursor e.Cursor, raw string) (e.Page, error) {
	end := strings.LastIndexByte(raw, '\n') + 1
	lines := strings.Split(logfilter.Redact(raw[:end]), "\n")
	lines = lines[:len(lines)-1]
	prefix := func(n int) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(lines[:n], "\n")))) }
	start := cursor.Line
	if cursor != (e.Cursor{}) && (cursor.Ref != r || start < 0 || start > len(lines) || prefix(start) != cursor.Prefix) {
		return e.Page{}, e.ErrReference
	}
	next := min(start+100, len(lines))
	return e.Page{Lines: slices.Clone(lines[start:next]), More: next < len(lines), Next: e.Cursor{Ref: r, Line: next, Prefix: prefix(next)}}, nil
}
