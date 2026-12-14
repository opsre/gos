package capability

import (
	"errors"
	"testing"
)

func TestCatalog(t *testing.T) {
	var c Catalog
	d := sample()
	if err := c.Publish(d); err != nil {
		t.Fatal(err)
	}
	if err := c.Publish(d); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	other := d
	other.Ref.Key = "analyze"
	other.Category = Check
	if err := c.Publish(other); err != nil {
		t.Fatal(err)
	}
	if len(c.List(Build)) != 1 || len(c.List(Deploy)) != 0 || c.List("")[0].Ref != other.Ref {
		t.Fatal(c.List(""))
	}
	if _, err := c.Lookup(Ref{d.Ref.Key, "v2"}); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
}
