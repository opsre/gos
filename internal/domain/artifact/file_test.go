package artifact

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

func TestPinFileBytes(t *testing.T) {
	for _, format := range []string{"JAR", "zip", "tar.gz", "bin"} {
		t.Run(format, func(t *testing.T) {
			data := "\x00\xffdata"
			size := int64(len(data))
			d := FileDeclaration{Name: "server", RepositoryID: "store", ObjectKey: "builds/app." + format, ObjectVersion: "obj-1", SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(data))), Format: format, SizeBytes: &size}
			o, err := d.Output()
			if err != nil {
				t.Fatal(err)
			}
			pin, err := o.FilePin()
			if err != nil || pin.Location.ObjectVersion != "obj-1" || pin.Format != strings.ToLower(format) {
				t.Fatal(pin, err)
			}
			size = 0
			if ok, err := pin.Match(strings.NewReader(data)); !ok || err != nil {
				t.Fatal(ok, err)
			}
			if ok, err := pin.Match(strings.NewReader("abcdef")); ok || err != nil {
				t.Fatal("wrong content", ok, err)
			}
			if ok, err := pin.Match(iotest.ErrReader(io.ErrUnexpectedEOF)); ok || !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Fatal("read error", ok, err)
			}
			pin.SizeBytes = &size
			if ok, err := pin.Match(strings.NewReader(data)); ok || err != nil {
				t.Fatal("zero is not unknown", ok, err)
			}
			pin.SizeBytes = nil
			if ok, err := pin.Match(strings.NewReader(data)); !ok || err != nil {
				t.Fatal("unknown size", ok, err)
			}
		})
	}
}

func TestFileDeclarationWithoutDigest(t *testing.T) {
	d := FileDeclaration{Name: "server", RepositoryID: "store", ObjectKey: "builds/app", Format: "bin"}
	o, err := d.Output()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := o.FilePin(); !errors.Is(err, ErrInvalid) {
		t.Fatal("pinned a pending claim")
	}
	for _, key := range []string{"", "/absolute", "C:\\dir", "a/../b", "app?token=x", "a#frag", "a%2Fb", "https://store.invalid/app"} {
		d.ObjectKey = key
		if _, err := d.Output(); !errors.Is(err, ErrInvalid) {
			t.Errorf("accepted %q", key)
		}
	}
}
