package files

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCopyAndOverwrite(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	if err := os.Mkdir(src, 0755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(src, "sample")
	for _, v := range []string{"long value", "short"} {
		if err := WriteFile(file, v); err != nil {
			t.Fatal(err)
		}
	}
	if !CopyFile(file, file) || CopyPath(src, filepath.Join(src, "sub")) || !CopyPath(src, filepath.Join(dir, "copy")) {
		t.Fatal("copy failed")
	}
	b, err := os.ReadFile(filepath.Join(dir, "copy", "sample"))
	if err != nil || string(b) != "short" {
		t.Fatal(string(b), err)
	}
}
