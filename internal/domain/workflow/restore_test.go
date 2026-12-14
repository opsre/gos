package workflow

import (
	"strings"
	"testing"
)

func TestRestore(t *testing.T) {
	w := flow("a")
	w.Nodes[0].Values = map[string]string{"flag": "true"}
	b := bindings(w)
	v, err := Freeze(w, b)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "{}", strings.Replace(v.Storage(), "true", "false", 1), strings.Replace(v.Storage(), "vault-id", "different", 1)} {
		if _, err = Restore(bad, v.Hash()); err == nil {
			t.Fatal("damaged snapshot accepted")
		}
	}
	if _, err = Restore(v.Storage(), strings.Repeat("a", 64)); err == nil {
		t.Fatal("changed hash")
	}
	restored, err := Restore(v.Storage(), v.Hash())
	s, _ := restored.unpack()
	if err != nil || s.Bindings["a"].Revision() != b["a"].Revision() || s.Workflow.Nodes[0].Values["flag"] != "true" {
		t.Fatal(err)
	}
}
