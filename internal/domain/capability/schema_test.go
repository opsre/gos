package capability

import "testing"

func TestSchema(t *testing.T) {
	d := sample()
	d.Inputs.Fields = []Field{{Key: "branch", Type: Choice, Choices: []string{"main", "dev"}}, {Key: "count", Type: Integer, Optional: true}, {Key: "debug", Type: Boolean}}
	var c Catalog
	if err := c.Publish(d); err != nil {
		t.Fatal(err)
	}
	d.Inputs.Fields[0].Choices[0] = "changed"
	r, _ := c.Lookup(d.Ref)
	if r.Inputs.ValidateValues(map[string]string{"branch": "main", "debug": "false"}, nil) != nil {
		t.Fatal("aliased")
	}
	for _, bad := range []map[string]string{nil, {"branch": "dev", "debug": "1"}, {"branch": "dev", "debug": "false", "count": "1.2"}, {"branch": "other", "debug": "true"}, {"branch": "dev", "debug": "true", "unknown": "bad"}} {
		if r.Inputs.ValidateValues(bad, nil) == nil {
			t.Fatal(bad)
		}
	}
}
