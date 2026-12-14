package jenkins

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
)

func TestJenkinsSubmissionBaseline(t *testing.T) {
	for _, tc := range []struct {
		name              string
		params            map[string]string
		omitFirstLocation bool
		want              []string
		wantErr           bool
	}{
		{"no params", nil, false, []string{"/job/demo/build"}, false},
		{"accepted without location", nil, true, []string{"/job/demo/build", "/job/demo/buildWithParameters"}, false},
		{"parameters without location", map[string]string{"TARGET": "a,b"}, true, []string{"/job/demo/buildWithParameters"}, true},
		{"parameters", map[string]string{"TARGET": "a,b"}, false, []string{"/job/demo/buildWithParameters"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			var paths []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				paths = append(paths, r.URL.Path)
				if r.Method != http.MethodPost {
					t.Errorf("unexpected method %s", r.Method)
				}
				if tc.params != nil {
					if err := r.ParseForm(); err != nil || !slices.Equal(r.PostForm["TARGET"], []string{"a", "b"}) {
						t.Error("expected two form values")
					}
				}
				if !tc.omitFirstLocation || len(paths) > 1 {
					w.Header().Set("Location", fmt.Sprintf("/queue/item/%d/", len(paths)))
				}
				w.WriteHeader(http.StatusCreated)
			}))
			defer server.Close()
			client := NewClient(Config{BaseURL: server.URL, TimeoutSec: 5})
			location, err := client.TriggerBuild(t.Context(), "demo", tc.params)
			mu.Lock()
			defer mu.Unlock()
			if !slices.Equal(paths, tc.want) || (err != nil) != tc.wantErr {
				t.Fatalf("paths=%v err=%v", paths, err)
			}
			if err == nil && location != fmt.Sprintf("/queue/item/%d/", len(paths)) {
				t.Fatalf("queue=%q", location)
			}
		})
	}
}
