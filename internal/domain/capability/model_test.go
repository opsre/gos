package capability

import "testing"

func sample() Definition {
	return Definition{Ref: Ref{"build.app", "v1"}, Category: Build, Title: "构建应用"}
}
func TestDefinition(t *testing.T) {
	if sample().Validate() != nil {
		t.Fatal("valid contract")
	}
	for _, bad := range []Ref{{}, {"a", "latest"}, {"a:1", "v1"}, {"a", "v1:1"}, {"a", "*"}} {
		if bad.Valid() {
			t.Fatal(bad)
		}
	}
	d := sample()
	d.Category = "jenkins"
	if d.Validate() == nil {
		t.Fatal("tool is not a category")
	}
}
