package capability

import "testing"

func TestVersions(t *testing.T) {
	var c Catalog
	v1 := sample()
	v2 := v1
	v2.Ref.Version = "v2"
	v2.Title = "新版"
	if c.Publish(v1) != nil || c.Publish(v2) != nil || c.Retire(v1.Ref) != nil {
		t.Fatal("publish")
	}
	if c.Publish(v1) != ErrConflict || len(c.List("")) != 1 {
		t.Fatal("replaced retired version")
	}
	if _, err := c.Lookup(v1.Ref); err != ErrUnavailable {
		t.Fatal(err)
	}
	if d, err := c.Historical(v1.Ref); err != nil || d.Title != v1.Title {
		t.Fatal(d, err)
	}
}
