package artifact

import "fmt"

// Binding is an allowed logical repository namespace, not a credential.
type Binding struct {
	ApplicationID string `json:"application_id"`
	RepositoryID  string `json:"repository_id"`
	Kind          Kind   `json:"kind"`
	Prefix        string `json:"prefix"`
}

func (b Binding) Validate() error {
	if !validID(b.ApplicationID, 64) {
		return fmt.Errorf("%w: binding application", ErrInvalid)
	}
	test := Output{Kind: b.Kind, Name: "probe", Location: Location{RepositoryID: b.RepositoryID, Path: "probe"}}
	if b.Prefix != "" {
		test.Location.Path = b.Prefix + "/probe"
	}
	if b.Kind == File {
		test.Format = "bin"
	}
	return test.normalize()
}
