// Package outputs packs what an output-only submission gives into one archive of files named by test ordinal.
package outputs

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/brawler2011/gate/backend/pkg"
)

const (
	MaxBytes     = 64 << 20
	MaxFileBytes = 16 << 20
	// MaxFiles also counts skipped archive entries, so their metadata stays bounded.
	MaxFiles = 10000
)

type File struct {
	Name string
	Data io.Reader
}

// Key is where object storage keeps a packed archive.
func Key(sha256 string) string { return "submission-outputs/" + sha256 }

// Ordinal reads a test ordinal from the digits ending a file name, before or after its extension: 01.out, output_1.txt, test.3.
func Ordinal(name string) (uint64, bool) {
	base := path.Base(strings.ReplaceAll(name, "\\", "/"))
	for _, s := range []string{strings.TrimSuffix(base, path.Ext(base)), base} {
		digits := len(s) - len(strings.TrimRight(s, "0123456789"))
		if digits == 0 || digits > 9 {
			continue
		}
		n, err := strconv.ParseUint(s[len(s)-digits:], 10, 64)
		return n, err == nil && n > 0
	}
	return 0, false
}

func invalid(code *pkg.Error, params map[string]any, format string, args ...any) error {
	return pkg.AtField("/files", pkg.Invalid(code, fmt.Sprintf(format, args...), params))
}

type Archive struct {
	Data        []byte
	SHA256      string
	ContentHash string
}

// Pack normalizes loose files and ZIP entries by test ordinal.
func Pack(files []File) (Archive, error) {
	byOrdinal := map[uint64][]byte{}
	total, count := 0, 0
	tooMany := invalid(pkg.ErrTooLarge, map[string]any{"max": MaxFiles}, "more than %d files", MaxFiles)
	add := func(name string, data []byte) error {
		n, ok := Ordinal(name)
		switch {
		case !ok:
			return invalid(pkg.ErrFormat, map[string]any{"value": name}, "%s does not end with a test number", name)
		case byOrdinal[n] != nil:
			return invalid(pkg.ErrDuplicate, map[string]any{"value": name}, "test %d has more than one output", n)
		case len(data) > MaxFileBytes:
			return invalid(pkg.ErrTooLarge, map[string]any{"max": MaxFileBytes}, "output %s is too large", name)
		case total+len(data) > MaxBytes:
			return invalid(pkg.ErrTooLarge, map[string]any{"max": MaxBytes}, "outputs are too large")
		}
		total += len(data)
		byOrdinal[n] = data
		return nil
	}
	for _, f := range files {
		if count++; count > MaxFiles {
			return Archive{}, tooMany
		}
		data, err := io.ReadAll(io.LimitReader(f.Data, MaxBytes+1))
		if err != nil {
			return Archive{}, fmt.Errorf("read %s: %w", f.Name, err)
		}
		if !strings.EqualFold(path.Ext(f.Name), ".zip") {
			if err := add(f.Name, data); err != nil {
				return Archive{}, err
			}
			continue
		}
		if len(data) > MaxBytes {
			return Archive{}, invalid(pkg.ErrTooLarge, map[string]any{"max": MaxBytes}, "archive %s is too large", f.Name)
		}
		z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return Archive{}, invalid(pkg.ErrFormat, map[string]any{"value": f.Name}, "%s is not a zip archive", f.Name)
		}
		if count += len(z.File); count > MaxFiles {
			return Archive{}, tooMany
		}
		for _, entry := range z.File {
			// Finder adds __MACOSX/ and ._ metadata to the archives it makes.
			if entry.FileInfo().IsDir() || strings.HasPrefix(path.Base(entry.Name), ".") || strings.HasPrefix(entry.Name, "__MACOSX/") {
				continue
			}
			r, err := entry.Open()
			if err != nil {
				return Archive{}, invalid(pkg.ErrFormat, map[string]any{"value": entry.Name}, "cannot read %s: %v", entry.Name, err)
			}
			data, err := io.ReadAll(io.LimitReader(r, MaxFileBytes+1))
			r.Close()
			if err != nil {
				return Archive{}, invalid(pkg.ErrFormat, map[string]any{"value": entry.Name}, "cannot read %s: %v", entry.Name, err)
			}
			if err := add(entry.Name, data); err != nil {
				return Archive{}, err
			}
		}
	}
	if len(byOrdinal) == 0 {
		return Archive{}, invalid(pkg.ErrRequired, nil, "no outputs submitted")
	}
	var archive bytes.Buffer
	w := zip.NewWriter(&archive)
	content := sha256.New()
	for _, n := range slices.Sorted(maps.Keys(byOrdinal)) {
		var header [16]byte
		binary.BigEndian.PutUint64(header[:8], n)
		binary.BigEndian.PutUint64(header[8:], uint64(len(byOrdinal[n])))
		content.Write(header[:])
		content.Write(byOrdinal[n])
		entry, err := w.CreateHeader(&zip.FileHeader{Name: strconv.FormatUint(n, 10), Method: zip.Deflate})
		if err != nil {
			return Archive{}, fmt.Errorf("pack output %d: %w", n, err)
		}
		if _, err := entry.Write(byOrdinal[n]); err != nil {
			return Archive{}, fmt.Errorf("pack output %d: %w", n, err)
		}
	}
	if err := w.Close(); err != nil {
		return Archive{}, fmt.Errorf("pack outputs: %w", err)
	}
	sum := sha256.Sum256(archive.Bytes())
	return Archive{Data: archive.Bytes(), SHA256: hex.EncodeToString(sum[:]), ContentHash: hex.EncodeToString(content.Sum(nil))}, nil
}
