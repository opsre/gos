// Package execution contains native adapters. Transport and operation
// allowlists are installed by the platform, never taken from workflow input.
package execution

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	e "gos/internal/domain/execution"
)

var number = regexp.MustCompile(`^[1-9][0-9]{0,18}$`)

type Jenkins struct {
	base   url.URL
	client http.Client
	jobs   map[string]string
}

func NewJenkins(base string, transport http.RoundTripper, jobs map[string]string) (*Jenkins, error) {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" || u.Scheme != "https" && u.Scheme != "http" || transport == nil {
		return nil, e.ErrUnavailable
	}
	u.Path = strings.TrimRight(u.Path, "/")
	j := &Jenkins{base: *u, jobs: map[string]string{}, client: http.Client{Transport: transport, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	for op, job := range jobs {
		path := ""
		for _, part := range strings.Split(job, "/") {
			if part == "" || part == "." || part == ".." || strings.ContainsAny(part, "?#%\\") {
				return nil, e.ErrUnavailable
			}
			path += "/job/" + part
		}
		j.jobs[op] = path
	}
	return j, nil
}
func (j *Jenkins) endpoint(path string) string { u := j.base; u.Path += path; return u.String() }

func (j *Jenkins) Submit(ctx context.Context, r e.Request) e.Submission {
	job := j.jobs[r.Binding.Implementation.Operation]
	if job == "" || r.Binding.Instance.Adapter != "jenkins" || len(r.Args.Artifacts) != 0 || ctx.Err() != nil {
		return e.Submission{Outcome: e.Rejected}
	}
	form := url.Values{}
	for k, v := range r.Args.Values {
		form.Set(k, v)
	}
	path := job + "/build"
	if len(form) > 0 {
		path += "WithParameters"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, j.endpoint(path), strings.NewReader(form.Encode()))
	if err != nil {
		return e.Submission{Outcome: e.Rejected}
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := j.client.Do(req)
	if err != nil {
		return e.Submission{Outcome: e.Unknown}
	}
	defer resp.Body.Close()
	if resp.StatusCode == 400 || resp.StatusCode == 401 || resp.StatusCode == 403 || resp.StatusCode == 404 {
		return e.Submission{Outcome: e.Rejected}
	}
	loc, err := resp.Location()
	if resp.StatusCode != 201 || err != nil || loc.Scheme != j.base.Scheme || loc.Host != j.base.Host || loc.User != nil || loc.RawQuery != "" || loc.Fragment != "" {
		return e.Submission{Outcome: e.Unknown}
	}
	id, ok := strings.CutPrefix(strings.TrimSuffix(loc.Path, "/"), j.base.Path+"/queue/item/")
	if !ok || !number.MatchString(id) {
		return e.Submission{Outcome: e.Unknown}
	}
	return e.Submission{Outcome: e.Accepted, Ref: r.Reference("queue:"+id, "")}
}

func (j *Jenkins) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, j.endpoint(path), nil)
	if err != nil {
		return e.ErrReference
	}
	resp, err := j.client.Do(req)
	if err != nil {
		return e.ErrUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out) != nil {
		return e.ErrUnavailable
	}
	return nil
}
func (j *Jenkins) Features() e.Features {
	return e.Features{Observe: true, Reconcile: true, Logs: true}
}
func (j *Jenkins) Reconcile(ctx context.Context, r e.Reference) (e.Observation, error) {
	return j.Observe(ctx, r)
}
