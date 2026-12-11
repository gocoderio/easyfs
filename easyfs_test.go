package easyfs

import (
	"io"
	"testing"
)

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
