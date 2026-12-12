package file

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCopyFileWrappers(t *testing.T) {
	for _, tc := range []struct {
		name string
		copy func(string, string, string) error
	}{
		{"directory", func(src, dst, style string) error {
			return CopyFile(src, filepath.Dir(dst), style)
		}},
		{"exact", CopySingleFile},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			src := filepath.Join(dir, "source", "sample")
			dst := filepath.Join(dir, "destination", "sample")
			for _, name := range []string{filepath.Dir(src), filepath.Dir(dst)} {
				if err := os.Mkdir(name, 0700); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(src, []byte("first"), 0640); err != nil {
				t.Fatal(err)
			}
			if err := tc.copy(src, dst, "overwrite"); err != nil {
				t.Fatal(err)
			}
			check := func(want string) {
				t.Helper()
				got, err := os.ReadFile(dst)
				if err != nil || string(got) != want {
					t.Fatalf("copy contents = %q, err = %v; want %q", got, err, want)
				}
				info, err := os.Stat(dst)
				if err != nil {
					t.Fatal(err)
				}
				if info.Mode().Perm() != 0640 {
					t.Fatalf("mode = %o", info.Mode().Perm())
				}
			}
			check("first")
			if err := os.WriteFile(src, []byte("second"), 0640); err != nil {
				t.Fatal(err)
			}
			if err := tc.copy(src, dst, "skip"); err != nil {
				t.Fatal(err)
			}
			check("first")
			if err := tc.copy(src, dst, "overwrite"); err != nil {
				t.Fatal(err)
			}
			check("second")
			if err := tc.copy(filepath.Join(dir, "absent"), filepath.Join(dir, "destination", "absent"), "overwrite"); err == nil {
				t.Fatal("expected an error for missing source")
			}
		})
	}
}
