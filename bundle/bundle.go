package bundle

import (
	"crypto/sha3"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

const (
	// one entrypoint to rule them all
	// one entrypoint to find them
	// one entrypoint to bring them all
	// and in the darkness require() them
	Entrypoint = "main"
	EntrypointFilename = Entrypoint + ".luau"
	// (okay, init.luau doesn't work since *that* RFC)
	InvalidEntrypoint = "init.luau"
	DataDir = "./data"
	ProgramsDir = DataDir + "/programs"
	// MaxUnbundledSize is the most data a bundle's files can decompress to, so a small bundle can't fill up all of a peer's memory.
	MaxUnbundledSize = 64 << 20
)

var errNoEntrypoint = fmt.Errorf("entrypoint (%s) not found", EntrypointFilename)

func Bundle(path string) (b []byte, err error) {
	var cFiles []File

	// walk through the directory
	if err = filepath.WalkDir(path, func(p string, info os.DirEntry, err error) error {
		if err != nil || info.IsDir() {
			return err
		}

		if bf, err := bundleFile(path, p); err != nil {
			return err
		} else if bf.path == EntrypointFilename {
			cFiles = append([]File{bf}, cFiles...) // entrypoint goes first
		} else if bf.path == InvalidEntrypoint {
			return fmt.Errorf("invalid filename: %s", InvalidEntrypoint)
		} else {
			cFiles = append(cFiles, bf)
		}

		return nil
	}); err != nil {
		return
	}

	if len(cFiles) == 0 || cFiles[0].path != EntrypointFilename {
		return nil, errNoEntrypoint
	}

	// write compressed files
	for _, c := range cFiles {
		// add file length as uvarint
		b = binary.AppendUvarint(b, uint64(len(c.data)))
		b = append(b, c.data...)
	}

	return
}

// BundleStored reports whether the bundle with a hash is stored in the programs directory.
func BundleStored(hexhash string) bool {
	_, err := os.Stat(filepath.Join(ProgramsDir, hexhash, EntrypointFilename))

	return err == nil
}

// Unbundle decompresses the files of a bundle. Bundles come from other peers, so nothing about their contents can be trusted.
func Unbundle(b []byte) (fs []File, err error) {
	if len(b) == 0 {
		return nil, errors.New("bad bundle: 0 length")
	}

	remaining := int64(MaxUnbundledSize)

	for len(b) > 0 {
		// read file length
		l, n := binary.Uvarint(b)
		if n <= 0 {
			return nil, errors.New("bad bundle: invalid file length")
		}

		b = b[n:]

		if l > uint64(len(b)) {
			return nil, errors.New("bad bundle: file length exceeds bundle length")
		}

		// read file
		f, err := decompress(b[:l], remaining)
		if err != nil {
			return nil, fmt.Errorf("bad bundle: %w", err)
		}

		if !filepath.IsLocal(filepath.FromSlash(f.path)) {
			return nil, fmt.Errorf("bad bundle: invalid file path %q", f.path)
		}

		b = b[l:]
		remaining -= int64(len(f.data))
		fs = append(fs, f)
	}

	return
}

func writeFiles(dir string, fs []File) (err error) {
	for _, f := range fs {
		p := filepath.Join(dir, filepath.FromSlash(f.path))

		if err = os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return
		}

		if err = os.WriteFile(p, f.data, 0o644); err != nil {
			return
		}
	}

	return
}

// UnbundleToDir stores a bundle's files in the programs directory, under the hash of the bundle.
func UnbundleToDir(b []byte) (entrypath string, err error) {
	hash := sha3.Sum256(b)
	hexhash := hex.EncodeToString(hash[:])
	path := filepath.Join(ProgramsDir, hexhash)
	entrypath = filepath.Join(path, EntrypointFilename)

	if BundleStored(hexhash) {
		return
	}

	fs, err := Unbundle(b)
	if err != nil {
		return
	}

	if !slices.ContainsFunc(fs, func(f File) bool {
		return f.path == EntrypointFilename
	}) {
		return "", errNoEntrypoint
	}

	if err = os.MkdirAll(ProgramsDir, 0o755); err != nil {
		return
	}

	// write everything to a temporary directory first, so a program is either stored completely or not at all
	tmp, err := os.MkdirTemp(ProgramsDir, ".unbundle-")
	if err != nil {
		return
	}

	defer os.RemoveAll(tmp)

	if err = os.Chmod(tmp, 0o755); err != nil {
		return
	}

	if err = writeFiles(tmp, fs); err != nil {
		return
	}

	if err = os.Rename(tmp, path); err == nil || BundleStored(hexhash) {
		return entrypath, nil // if the same bundle was stored in the meantime, that one is just as good
	}

	// an incomplete program is in the way
	if err = os.RemoveAll(path); err != nil {
		return
	}

	return entrypath, os.Rename(tmp, path)
}
