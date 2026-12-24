package bundle

import (
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
)

type File struct {
	path string
	data []byte
}

const gzheaderLen = 10

var gzheader = [gzheaderLen]byte{0x1f, 0x8b, 0x08, 0x08, 0x00, 0x00, 0x00, 0x00, 0x02, 0xff}

func compress(n string, f []byte) (cf File, err error) {
	var b bytes.Buffer

	w := gzip.NewWriter(&b)
	w.Name = n

	if _, err = w.Write(f); err != nil {
		return
	}

	if err = w.Close(); err != nil {
		return
	}

	return File{n, b.Bytes()[gzheaderLen:]}, nil // remove the header
}

// bundleFile compresses the file at p, naming it by its slash-separated path relative to root.
func bundleFile(root, p string) (bf File, err error) {
	name, err := filepath.Rel(root, p)
	if err != nil {
		return
	}

	f, err := os.ReadFile(p)
	if err != nil {
		return
	}

	return compress(filepath.ToSlash(name), f)
}

func decompress(c []byte) (f File, err error) {
	var b bytes.Buffer

	r, err := gzip.NewReader(bytes.NewReader(append(gzheader[:], c...))) // add the header
	if err != nil {
		return
	}

	if _, err = b.ReadFrom(r); err != nil {
		return
	}

	if err = r.Close(); err != nil {
		return
	}

	return File{r.Name, b.Bytes()}, nil
}
