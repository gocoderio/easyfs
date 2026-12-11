package easyfs

import (
	"errors"
	"io"
	"io/fs"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
)

// names returns the file system's file names, sorted.
func names(fsys MapFS) string {
	var list []string
	fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			list = append(list, name)
		}
		return nil
	})
	sort.Strings(list)
	return strings.Join(list, " ")
}

// TestConformance runs Go's own checks for fs.FS implementations.
func TestConformance(t *testing.T) {
	fsys := MapFS{}
	fsys.WriteFile("hello.txt", []byte("hi"), 0o644)
	fsys.WriteFile("dir/a.txt", []byte("a"), 0o644)
	fsys.WriteFile("dir/sub/b.txt", []byte("bb"), 0o644)
	fsys.Mkdir("empty", 0o755)
	if err := fstest.TestFS(fsys, "hello.txt", "dir/a.txt", "dir/sub/b.txt", "empty"); err != nil {
		t.Fatal(err)
	}
}

// TestBadNames checks that invalid names return errors instead of panicking.
func TestBadNames(t *testing.T) {
	fsys := MapFS{}
	fsys.WriteFile("a.txt", []byte("a"), 0o644)
	for _, name := range []string{"", "/", ".", "a//b", "../a", "a/"} {
		if err := fsys.WriteFile(name, nil, 0o644); !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("WriteFile(%q) = %v, want fs.ErrInvalid", name, err)
		}
		if _, err := fsys.Create(name); !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("Create(%q) = %v, want fs.ErrInvalid", name, err)
		}
		if err := fsys.Mkdir(name, 0o755); !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("Mkdir(%q) = %v, want fs.ErrInvalid", name, err)
		}
		if err := fsys.Remove(name); !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("Remove(%q) = %v, want fs.ErrInvalid", name, err)
		}
		if err := fsys.Rename("a.txt", name); !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("Rename(a.txt, %q) = %v, want fs.ErrInvalid", name, err)
		}
		if err := fsys.Rename(name, "b.txt"); !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("Rename(%q, b.txt) = %v, want fs.ErrInvalid", name, err)
		}
	}
	// A leading "/" is dropped.
	if err := fsys.WriteFile("/b.txt", []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := names(fsys); got != "a.txt b.txt" {
		t.Errorf("files = %q", got)
	}
}

func TestRename(t *testing.T) {
	fsys := MapFS{}
	fsys.WriteFile("a.txt", []byte("a"), 0o644)
	fsys.WriteFile("old/x.txt", []byte("x"), 0o644)
	fsys.WriteFile("old/sub/y.txt", []byte("y"), 0o644)

	if err := fsys.Rename("missing.txt", "b.txt"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("rename of a missing file = %v, want fs.ErrNotExist", err)
	}
	if err := fsys.Rename("a.txt", "b.txt"); err != nil {
		t.Fatal(err)
	}
	if data, _ := fsys.ReadFile("b.txt"); string(data) != "a" {
		t.Errorf("b.txt = %q", data)
	}

	// A directory moves with everything in it.
	if err := fsys.Rename("old", "new"); err != nil {
		t.Fatal(err)
	}
	if got := names(fsys); got != "b.txt new/sub/y.txt new/x.txt" {
		t.Errorf("after renaming a directory: %q", got)
	}
	if err := fsys.Rename("new", "new/inside"); !errors.Is(err, fs.ErrInvalid) {
		t.Errorf("rename into itself = %v, want fs.ErrInvalid", err)
	}
	if err := fsys.Rename("b.txt", "new"); !errors.Is(err, fs.ErrExist) {
		t.Errorf("rename of a file over a directory = %v, want fs.ErrExist", err)
	}
}

func TestRemove(t *testing.T) {
	fsys := MapFS{}
	fsys.WriteFile("dir/a.txt", []byte("a"), 0o644)
	fsys.Mkdir("empty", 0o755)

	if err := fsys.Remove("missing.txt"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("remove of a missing file = %v, want fs.ErrNotExist", err)
	}
	if err := fsys.Remove("dir"); err == nil {
		t.Error("remove of a directory with files in it succeeded")
	}
	for _, name := range []string{"dir/a.txt", "empty"} {
		if err := fsys.Remove(name); err != nil {
			t.Errorf("Remove(%q) = %v", name, err)
		}
	}
	if got := names(fsys); got != "" {
		t.Errorf("files left: %q", got)
	}
}

func TestCopyIsIndependent(t *testing.T) {
	fsys := MapFS{}
	fsys.WriteFile("a.txt", []byte("aaa"), 0o644)
	if err := fsys.Copy("b.txt", "a.txt"); err != nil {
		t.Fatal(err)
	}
	fsys["b.txt"].Data[0] = 'B' // changing the copy must not change the original
	if data, _ := fsys.ReadFile("a.txt"); string(data) != "aaa" {
		t.Errorf("original changed to %q", data)
	}
	if err := fsys.Copy("d.txt", "missing.txt"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("copy of a missing file = %v, want fs.ErrNotExist", err)
	}
}

func TestMkdirKeepsExistingFile(t *testing.T) {
	fsys := MapFS{}
	fsys.WriteFile("a.txt", []byte("a"), 0o644)
	if err := fsys.Mkdir("a.txt", 0o755); !errors.Is(err, fs.ErrExist) {
		t.Errorf("Mkdir over a file = %v, want fs.ErrExist", err)
	}
	if data, _ := fsys.ReadFile("a.txt"); string(data) != "a" {
		t.Errorf("a.txt = %q", data)
	}
	if err := fsys.WriteFile("dir/x.txt", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := fsys.WriteFile("dir", nil, 0o644); !errors.Is(err, fs.ErrExist) {
		t.Errorf("WriteFile over a directory = %v, want fs.ErrExist", err)
	}
}

func TestAddFile(t *testing.T) {
	// Add a file to the filesystem
	FS := MapFS{}
	err := FS.WriteFile("hello.txt", []byte("Hello, world!"), 0777)
	if err != nil {
		t.Errorf("Error adding file to filesystem: %v", err)
	}

	// Check that the file was added successfully
	if _, err := FS.Open("hello.txt"); err != nil {
		t.Errorf("Error opening file: %v", err)
	}
}

func TestAddDir(t *testing.T) {
	// Add a directory to the filesystem
	FS := MapFS{}
	err := FS.Mkdir("mydir", 0777)
	if err != nil {
		t.Errorf("Error adding directory to filesystem: %v", err)
	}

	// Check that the directory was added successfully
	if _, err := FS.Open("mydir"); err != nil {
		t.Errorf("Error opening directory: %v", err)
	}
}

func TestCreate(t *testing.T) {
	// Add a file to the filesystem
	FS := MapFS{}
	f, err := FS.Create("hello.txt")
	if err != nil {
		t.Errorf("Error creating file: %v", err)
	}
	defer f.Close()

	// Check that the file was added successfully
	if _, err := FS.Open("hello.txt"); err != nil {
		t.Errorf("Error opening file: %v", err)
	}
}

func TestWriteAtOffset(t *testing.T) {
	FS := MapFS{}
	f, err := FS.Create("log.txt")
	if err != nil {
		t.Fatal(err)
	}
	w := f.(*OpenMapFile)

	// Writes in a row add to the file instead of overwriting it.
	for _, s := range []string{"one ", "two ", "three"} {
		if n, err := w.Write([]byte(s)); err != nil || n != len(s) {
			t.Fatalf("Write(%q) = %d, %v", s, n, err)
		}
	}
	if data, _ := FS.ReadFile("log.txt"); string(data) != "one two three" {
		t.Errorf("after three writes: %q", data)
	}

	// After a Seek, Write overwrites from there and grows the file if needed.
	w.Seek(4, io.SeekStart)
	w.Write([]byte("TWO"))
	w.Seek(0, io.SeekEnd)
	w.Write([]byte("!"))
	if data, _ := FS.ReadFile("log.txt"); string(data) != "one TWO three!" {
		t.Errorf("after Seek and Write: %q", data)
	}
}
