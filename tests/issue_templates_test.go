package tests

import (
	"os"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestIssueForms(t *testing.T) {
	for _, name := range []string{"bug", "feature", "refactor"} {
		t.Run(name, func(t *testing.T) {
			source, err := os.ReadFile("../.github/ISSUE_TEMPLATE/" + name + ".yml")
			if err != nil {
				t.Fatal(err)
			}
			var form struct {
				Name, Description, Title string
				Body                     []struct {
					Type, ID    string
					Attributes  struct{ Label, Value string }
					Validations struct{ Required bool }
				}
			}
			if err := yaml.Unmarshal(source, &form); err != nil {
				t.Fatal(err)
			}
			if form.Name == "" || form.Description == "" || form.Title == "" {
				t.Fatal("missing form metadata")
			}
			ids := map[string]bool{}
			for _, field := range form.Body {
				if field.Type == "markdown" && field.Attributes.Value != "" {
					continue
				}
				if field.ID == "" || ids[field.ID] || field.Attributes.Label == "" || field.Type != "textarea" || !field.Validations.Required {
					t.Fatalf("invalid or duplicate required input: %q", field.ID)
				}
				ids[field.ID] = true
			}
			if len(ids) < 3 {
				t.Fatal("expected context, details and acceptance criteria")
			}
		})
	}
}
