package execution

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	c "gos/internal/domain/capability"
	e "gos/internal/domain/execution"
	adapter "gos/internal/infrastructure/execution"
)

func TestSandbox(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/job/app/build":
			calls.Add(1)
			w.Header().Set("Location", "/queue/item/7/")
			w.WriteHeader(201)
		case "/queue/item/7/api/json":
			fmt.Fprint(w, `{"executable":{"number":10}}`)
		case "/job/app/10/api/json":
			fmt.Fprint(w, `{"number":10,"queueId":7,"building":false,"result":"SUCCESS"}`)
		case "/job/app/10/wfapi/describe":
			fmt.Fprint(w, `{"stages":[]}`)
		case "/job/app/10/consoleText":
			fmt.Fprint(w, "build\ntoken=private\n")
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer srv.Close()
	j, err := adapter.NewJenkins(srv.URL, srv.Client().Transport, map[string]string{"op": "app"})
	if err != nil {
		t.Fatal(err)
	}
	s, u := testSession(t, j, "jenkins")
	ctx := t.Context()
	if _, err := s.Submit(ctx, u, map[string]string{"unexpected": "value"}, nil); err == nil {
		t.Fatal("unknown field")
	}
	sub, err := s.Submit(ctx, u, nil, nil)
	if err != nil || sub.Outcome != e.Accepted {
		t.Fatal(sub, err)
	}
	build, err := s.Observe(ctx, u, sub.Ref)
	if err != nil {
		t.Fatal(err)
	}
	done, err := s.Reconcile(ctx, u, build.Ref)
	if err != nil || done.State != e.Succeeded {
		t.Fatal(done, err)
	}
	logs, err := s.Logs(ctx, u, build.Ref, e.Cursor{})
	if err != nil || len(logs.Lines) != 2 || logs.Lines[1] != "[REDACTED]" {
		t.Fatal(err)
	}
	alt := s.Binding.Instance
	alt.Ref.Version = "v2"
	alt.Adapter = "agent"
	impl := s.Binding.Implementation
	impl.Adapter = "agent"
	impl.Ref.Version = "v2"
	if _, err := s.Center.Catalog.Bind(s.Binding.Target, impl, alt, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Submit(ctx, u, nil, nil); err != c.ErrConflict || calls.Load() != 1 {
		t.Fatal("stale binding executed", err)
	}
	if prior, err := s.Reconcile(ctx, u, build.Ref); err != nil || prior.State != e.Succeeded {
		t.Fatal("lost original reference", err)
	}
	s.Center.Policy.(*policy).deny = true
	if _, err := s.Reconcile(ctx, u, build.Ref); err != c.ErrDenied {
		t.Fatal("permission revoked", err)
	}
}
