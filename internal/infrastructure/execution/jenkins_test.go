package execution

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	c "gos/internal/domain/capability"
	e "gos/internal/domain/execution"
)

func request(adapter string) e.Request {
	return e.Request{Attempt: "a1", Binding: c.Binding{Instance: c.Instance{Adapter: adapter}, Implementation: c.Implementation{Operation: "op"}}}
}
func TestJenkins(t *testing.T) {
	var submitted atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/job/team/job/api/buildWithParameters":
			if r.Method != "POST" || r.FormValue("BRANCH") != "main" {
				t.Error("wrong form")
			}
			submitted.Add(1)
			w.Header().Set("Location", "/queue/item/7/")
			w.WriteHeader(201)
		case "/queue/item/7/api/json":
			fmt.Fprint(w, `{"executable":{"number":42}}`)
		case "/job/team/job/api/42/api/json":
			fmt.Fprint(w, `{"number":42,"queueId":7,"building":false,"result":"SUCCESS"}`)
		case "/job/team/job/api/42/wfapi/describe":
			fmt.Fprint(w, `{"stages":[{"id":"1","name":"test","status":"SUCCESS"}]}`)
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer server.Close()
	j, err := NewJenkins(server.URL, server.Client().Transport, map[string]string{"op": "team/api"})
	if err != nil {
		t.Fatal(err)
	}
	r := request("jenkins")
	r.Args.Values = map[string]string{"BRANCH": "main"}
	sub := j.Submit(t.Context(), r)
	if sub.Outcome != e.Accepted {
		t.Fatal(sub)
	}
	build, err := j.Observe(t.Context(), sub.Ref)
	if err != nil || build.Ref.ID != "build:42" {
		t.Fatal(build, err)
	}
	done, err := j.Reconcile(t.Context(), build.Ref)
	if err != nil || done.State != e.Succeeded || len(done.Steps) != 1 || submitted.Load() != 1 {
		t.Fatal(done, err)
	}
	build.Ref.Revision = "8"
	if _, err := j.Observe(t.Context(), build.Ref); err != e.ErrReference {
		t.Fatal("wrong queue")
	}
}
func TestNoBlindRepost(t *testing.T) {
	for _, location := range []string{"", "https://other.invalid/queue/item/1/", "/job/test/"} {
		var posts atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			posts.Add(1)
			w.Header().Set("Location", location)
			w.WriteHeader(201)
		}))
		j, err := NewJenkins(srv.URL, srv.Client().Transport, map[string]string{"op": "api"})
		if err != nil {
			t.Fatal(err)
		}
		result := j.Submit(t.Context(), request("jenkins"))
		srv.Close()
		if result.Outcome != e.Unknown || posts.Load() != 1 {
			t.Fatal(result, posts.Load())
		}
	}
}
