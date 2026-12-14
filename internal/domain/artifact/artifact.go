// Package artifact models content independently of release orders and CI vendors.
package artifact

import (
	"context"
	"errors"
	"time"
)

var (
	ErrInvalid       = errors.New("invalid artifact registration")
	ErrConflict      = errors.New("artifact registration conflict")
	ErrNotFound      = errors.New("artifact not found")
	ErrMissingOutput = errors.New("required output missing")
)

type Kind string

const (
	Image Kind = "image"
	File  Kind = "file"
)

type SourceKind string

const (
	CI       SourceKind = "ci"
	External SourceKind = "external"
)

// Source.ID is a producer attempt for CI or an import batch for external input.
// A repository or a mutable branch is never a producer identity.
type Source struct {
	Kind     SourceKind
	ID       string
	Revision string
}

// ContentKey is application-scoped; SHA256 is lowercase hex for both kinds.
type ContentKey struct {
	ApplicationID string
	Kind          Kind
	SHA256        string
}

type OriginKey struct {
	ApplicationID string
	SourceKind    SourceKind
	SourceID      string
	Name          string
}

type Location struct {
	RepositoryID  string
	Path          string
	ObjectVersion string
}

// Output is a declaration, not proof that the object exists or is trusted.
type Output struct {
	Name      string
	Kind      Kind
	Version   string
	Location  Location
	SHA256    string
	Format    string
	SizeBytes *int64
	Platform  string
}

type Registration struct {
	ApplicationID string
	ActorID       string
	RequestKey    string
	Source        Source
	Outputs       []Output
}

func (r Registration) OriginKey(name string) OriginKey {
	return OriginKey{r.ApplicationID, r.Source.Kind, r.Source.ID, name}
}

func (o Output) ContentKey(app string) (ContentKey, bool) {
	if o.SHA256 == "" {
		return ContentKey{}, false
	}
	return ContentKey{app, o.Kind, o.SHA256}, true
}

type CheckState string

const (
	MissingDigest  CheckState = "missing_digest"
	Pending        CheckState = "pending"
	Verified       CheckState = "verified"
	Unavailable    CheckState = "unavailable"
	Mismatch       CheckState = "mismatch"
	Untrusted      CheckState = "untrusted"
	ContentMatched CheckState = "content_matched"
)

// Receipt records the initial registration outcome, not current eligibility.
type Receipt struct {
	ID      string
	Results []Result
}

type Result struct {
	Name       string
	OriginID   string
	ArtifactID string
	LocationID string
	State      CheckState
}

// Origin preserves what the producer declared, even without an artifact ID.
type Origin struct {
	ID            string
	ApplicationID string
	ActorID       string
	Source        Source
	Output        Output
	ArtifactID    string
	LocationID    string
	CreatedAt     time.Time
}

type Check struct {
	ID             string
	OriginID       string
	LocationID     string
	State          CheckState
	CheckedBy      string
	CheckedAt      time.Time
	ObservedSHA256 string
	ObservedSize   int64
	EvidenceID     string
	ExpiresAt      time.Time
}

type Filter struct {
	Kind    Kind
	Version string
	Source  SourceKind
	After   string
	Limit   int
}

// Registry is a trusted persistence boundary; callers must authorize before using it.
type Registry interface {
	OriginStates(context.Context, string, []string, time.Time) (map[string]string, error)
	ListDeclarations(context.Context, string, Filter) ([]Origin, error)
	Disable(ctx context.Context, appID, artifactID, actorID string) error
	Disabled(ctx context.Context, appID, artifactID string) (bool, error)
	Register(context.Context, Registration) (Receipt, error)
	GetOrigin(context.Context, string, string) (Origin, error)
	FindOutput(context.Context, OriginKey) (Origin, error)
	ListOrigins(ctx context.Context, appID, artifactID, after string, limit int) ([]Origin, error)
	CurrentCheck(ctx context.Context, appID, originID string) (Check, error)
	AppendCheck(ctx context.Context, appID, previous string, check Check) (Check, error)
}

// Allows is necessary, never sufficient: deployment also rechecks current
// permissions, lifecycle, availability and the approved configuration.
func (c Check) Allows(o Origin, now time.Time) bool {
	return c.State == Verified && o.ArtifactID != "" && o.LocationID != "" && c.LocationID == o.LocationID &&
		c.OriginID == o.ID && c.CheckedBy != "" && c.CheckedBy != o.ActorID &&
		validID(c.EvidenceID, 128) && c.ExpiresAt.After(now) && c.ExpiresAt.Year() <= 2261 &&
		c.ObservedSHA256 != "" && c.ObservedSHA256 == o.Output.SHA256 &&
		(o.Output.SizeBytes == nil || *o.Output.SizeBytes == c.ObservedSize)
}
