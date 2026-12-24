package bundle

import (
	"bytes"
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
