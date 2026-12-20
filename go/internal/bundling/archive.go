// cspell:ignore Typeflag

package bundling

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"

	"github.com/may-journal/fitness-runner/go/pkg/bundle"
)

// member is one file of a bundle archive.
type member struct {
	name string
	mode int64
	data []byte
}

// writeArchive writes the archive name into out, holding program and the
// index, and its SHA-256 file beside it. It returns the archive's path.
func writeArchive(out, name, program string, index []byte) (string, error) {
	binary, err := os.ReadFile(program)
	if err != nil {
		return "", err
	}
	data, err := tarOf(member{bundle.Program, 0o755, binary}, member{bundle.IndexFile, 0o644, index})
	if err != nil {
		return "", err
	}
	path := filepath.Join(out, name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	sum := fmt.Sprintf("%x  %s\n", sha256.Sum256(data), name)
	return path, os.WriteFile(path+".sha256", []byte(sum), 0o644)
}

// tarOf is a tar archive of members, in order.
func tarOf(members ...member) ([]byte, error) {
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	for _, m := range members {
		if err := w.WriteHeader(&tar.Header{Name: m.name, Mode: m.mode, Size: int64(len(m.data)), Typeflag: tar.TypeReg, Format: tar.FormatPAX}); err != nil {
			return nil, err
		}
		if _, err := w.Write(m.data); err != nil {
			return nil, err
		}
	}
	err := w.Close()
	return buf.Bytes(), err
}
