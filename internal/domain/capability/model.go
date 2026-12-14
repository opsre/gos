// Package capability separates a versioned business contract from the
// adapter, native operation and authorized instance that implement it.
package capability

import (
	"errors"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	ErrInvalid     = errors.New("invalid capability contract")
	ErrConflict    = errors.New("capability version already published")
	ErrUnavailable = errors.New("capability or binding unavailable")
	ErrDenied      = errors.New("capability access denied")
	key            = regexp.MustCompile(`^[a-z][a-z0-9_.-]{0,47}$`)
)

type Ref struct{ Key, Version string }

func (r Ref) Valid() bool {
	return key.MatchString(r.Key) && key.MatchString(r.Version) && r.Version != "latest"
}
func (r Ref) String() string { return r.Key + ":" + r.Version }

type Category string

const (
	Build        Category = "build"
	Deploy       Category = "deploy"
	Check        Category = "check"
	Approval     Category = "approval"
	Notification Category = "notification"
)

type Definition struct {
	Ref      Ref
	Category Category
	Title    string
	Inputs   Schema
	Outputs  Schema
}

func (d Definition) Validate() error {
	switch d.Category {
	case Build, Deploy, Check, Approval, Notification:
	default:
		return ErrInvalid
	}
	if !d.Ref.Valid() || d.Title == "" || len(d.Title) > 160 || !utf8.ValidString(d.Title) || strings.TrimSpace(d.Title) != d.Title || strings.IndexFunc(d.Title, unicode.IsControl) >= 0 {
		return ErrInvalid
	}
	if err := d.Inputs.validate(); err != nil {
		return err
	}
	return d.Outputs.validate()
}

// Implementation identifies a platform-managed native operation, never
// executable text supplied by the caller.
type Implementation struct {
	Ref       Ref
	Contract  Ref
	Adapter   string
	Operation string
}
type Instance struct {
	Ref           Ref
	Adapter       string
	CredentialRef string `json:"-"`
}

// Step reports evidence from inside a node; it cannot be bound or dispatched.
type Step struct {
	ID    string
	Name  string
	State string
}
