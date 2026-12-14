package artifact

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"regexp"
	"strings"
)

type FileDeclaration struct {
	Name          string
	RepositoryID  string
	ObjectKey     string
	ObjectVersion string
	Version       string
	SHA256        string
	Format        string
	SizeBytes     *int64
}

var fileFormat = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.+_-]{0,31}$`)

func (d FileDeclaration) Output() (Output, error) {
	o := Output{Name: d.Name, Kind: File, Location: Location{RepositoryID: d.RepositoryID, Path: d.ObjectKey, ObjectVersion: d.ObjectVersion}, Version: d.Version, SHA256: d.SHA256, Format: d.Format, SizeBytes: d.SizeBytes}
	if err := o.normalize(); err != nil {
		return Output{}, fmt.Errorf("%w: %s", ErrInvalid, err)
	}
	return o, nil
}

func ValidFileFormat(s string) bool { return fileFormat.MatchString(s) }

func (o *Output) normalizeFile() error {
	version := o.Location.ObjectVersion
	if o.Platform != "" || !ValidFileFormat(o.Format) || !cleanText(version, 256) || strings.ContainsAny(version, "?#&") {
		return fmt.Errorf("invalid file attributes")
	}
	o.Format = strings.ToLower(o.Format)
	if o.SizeBytes != nil {
		size := *o.SizeBytes
		if size < 0 {
			return fmt.Errorf("negative file size")
		}
		o.SizeBytes = &size
	}
	return nil
}

type FilePin struct {
	Location  Location
	SHA256    string
	Format    string
	SizeBytes *int64
}

func (o Output) FilePin() (FilePin, error) {
	if o.Kind != File || o.SHA256 == "" || o.normalize() != nil {
		return FilePin{}, fmt.Errorf("%w: file cannot be pinned", ErrInvalid)
	}
	return FilePin{Location: o.Location, SHA256: o.SHA256, Format: o.Format, SizeBytes: o.SizeBytes}, nil
}

// Match compares the original bytes, without unpacking the file. A read error
// is not a checksum mismatch. The caller owns the stream and its timeout.
func (p FilePin) Match(src io.Reader) (bool, error) {
	h := sha256.New()
	n, err := io.Copy(h, src)
	if err != nil {
		return false, err
	}
	return (p.SizeBytes == nil || n == *p.SizeBytes) && hex.EncodeToString(h.Sum(nil)) == p.SHA256, nil
}
