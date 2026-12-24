package bundle

import (
	"bytes"
	"crypto/sha3"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

const testpath = "../test/programs"

func TestBundle(t *testing.T) {
	files, err := os.ReadDir(testpath)
	if err != nil {
		t.Fatal(err)
	}

	for _, f := range files {
		if !f.IsDir() {
			continue
		}

		path := testpath + "/" + f.Name()

		b, err := Bundle(path)
		if err != nil {
			t.Fatal(err)
		}

		t.Log("Bundle:", len(b))

		ub, err := Unbundle(b)
		if err != nil {
			t.Fatal(err)
		}

		t.Log("Unbundle:")

		for _, f := range ub {
			t.Log("  ", f.path, len(f.data))
		}

		// rebundle
		b2, err := Bundle(path)
		if err != nil {
			t.Fatal(err)
		}

		if !bytes.Equal(b, b2) {
			t.Fatal("rebundled bundle is different")
		}
	}
}

func TestBundlePaths(t *testing.T) {
	want, err := Bundle(testpath + "/web1")
	if err != nil {
		t.Fatal(err)
	}

	abs, err := filepath.Abs(testpath)
	if err != nil {
		t.Fatal(err)
	}

	t.Chdir(testpath)

	for _, path := range []string{"web1", "web1/", "./web1", "../programs/web1", filepath.Join(abs, "web1")} {
		b, err := Bundle(path)
		if err != nil {
			t.Errorf("bundle %s: %v", path, err)
		} else if !bytes.Equal(b, want) {
			t.Errorf("bundle %s differs from the others", path)
		}
	}
}

func TestBundleEmptyDir(t *testing.T) {
	if _, err := Bundle(t.TempDir()); err == nil {
		t.Error("expected an error for a directory without an entrypoint")
	}
}

func appendFile(t *testing.T, b []byte, name string, data []byte) []byte {
	t.Helper()

	f, err := compress(name, data)
	if err != nil {
		t.Fatal(err)
	}

	return append(binary.AppendUvarint(b, uint64(len(f.data))), f.data...)
}

func TestUnbundleInvalid(t *testing.T) {
	bundles := map[string][]byte{
		"empty": nil,
		"length past end": {5, 1, 2},
		"length overflow": append(binary.AppendUvarint(nil, 1<<64-1), 1, 2),
		"length unterminated": {0x80},
		"length over 64 bits": bytes.Repeat([]byte{0xff}, 11),
		"parent path": appendFile(t, nil, "../main.luau", nil),
		"nested parent path": appendFile(t, nil, "a/../../main.luau", nil),
		"absolute path": appendFile(t, nil, "/main.luau", nil),
		"empty path": appendFile(t, nil, "", nil),
		"too large": appendFile(t, nil, EntrypointFilename, make([]byte, MaxUnbundledSize+1)),
		"too large together": appendFile(t, appendFile(t, nil, EntrypointFilename, make([]byte, MaxUnbundledSize)), "a.luau", []byte{1}),
	}

	for name, b := range bundles {
		t.Run(name, func(t *testing.T) {
			if _, err := Unbundle(b); err == nil {
				t.Error("expected an error")
			}
		})
	}
}

func TestUnbundleToDir(t *testing.T) {
	t.Chdir(t.TempDir())

	if _, err := UnbundleToDir(appendFile(t, nil, "other.luau", nil)); err == nil {
		t.Error("expected an error for a bundle without an entrypoint")
	}

	b := appendFile(t, nil, EntrypointFilename, []byte("return 1"))
	b = appendFile(t, b, "dir/mod.luau", []byte("return 2"))

	// leftovers of an incomplete store are replaced
	hash := sha3.Sum256(b)
	incomplete := filepath.Join(ProgramsDir, hex.EncodeToString(hash[:]))

	if err := os.MkdirAll(incomplete, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(incomplete, "other.luau"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	for range 2 { // the second time, it's already stored
		entrypath, err := UnbundleToDir(b)
		if err != nil {
			t.Fatal(err)
		}

		if data, err := os.ReadFile(entrypath); err != nil || string(data) != "return 1" {
			t.Errorf("unexpected entrypoint: %q, %v", data, err)
		}

		if data, err := os.ReadFile(filepath.Join(filepath.Dir(entrypath), "dir", "mod.luau")); err != nil || string(data) != "return 2" {
			t.Errorf("unexpected module: %q, %v", data, err)
		}
	}

	if entries, err := os.ReadDir(ProgramsDir); err != nil || len(entries) != 1 {
		t.Errorf("expected only the stored program, got %v, %v", entries, err)
	}
}
