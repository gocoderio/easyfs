//go:build js && wasm

// This program checks that Go's os package works on easyfs.js. Run it with
// node js/test/run.mjs from the repository root.
package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

var passed, failed int

func check(name string, ok bool, detail ...any) {
	if ok {
		passed++
		fmt.Println("ok  ", name)
		return
	}
	failed++
	fmt.Println("FAIL", name, fmt.Sprint(detail...))
}

// skip reports a check that does not apply where the program is running.
func skip(name, why string) {
	fmt.Println("skip", name, "("+why+")")
}

func main() {
	fmt.Println("Go", runtime.Version(), runtime.GOOS+"/"+runtime.GOARCH)

	// A file the page put there before Go started (how lessons would be loaded).
	// run.mjs does that. Run anywhere else, for example in GoCoder, no page did.
	b, err := os.ReadFile("/home/src/hello/main.go")
	if errors.Is(err, fs.ErrNotExist) {
		skip("read a file the page preloaded", "nothing preloaded /home/src/hello/main.go")
	} else {
		check("read a file the page preloaded", err == nil && strings.Contains(string(b), "package main"), err)
	}

	// Start without what an earlier run in the same page left behind.
	os.RemoveAll("/home/work")
	os.RemoveAll("/home/out")

	check("MkdirAll", os.MkdirAll("/home/work/a/b", 0o755) == nil)
	check("WriteFile", os.WriteFile("/home/work/a/b/x.txt", []byte("hello\nworld\n"), 0o644) == nil)
	b, err = os.ReadFile("/home/work/a/b/x.txt")
	check("ReadFile", err == nil && string(b) == "hello\nworld\n", err, string(b))

	err = os.Chdir("/home/work")
	wd, _ := os.Getwd()
	check("Chdir and Getwd", err == nil && wd == "/home/work", err, wd)
	b, err = os.ReadFile("a/b/x.txt")
	check("relative path", err == nil && len(b) == 12, err)

	fi, err := os.Stat("a/b/x.txt")
	check("Stat file", err == nil && fi.Size() == 12 && fi.Mode().IsRegular() && fi.Mode().Perm() == 0o644, err, fi)
	fi, err = os.Stat("a")
	check("Stat dir", err == nil && fi.IsDir(), err)
	check("ModTime is recent", fi != nil && time.Since(fi.ModTime()) < time.Minute, fi)

	_, err = os.Stat("nope.txt")
	check("missing file is fs.ErrNotExist", errors.Is(err, fs.ErrNotExist), err)
	_, err = os.OpenFile("a/b/x.txt", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	check("O_EXCL on existing is fs.ErrExist", errors.Is(err, fs.ErrExist), err)

	f, err := os.OpenFile("log.txt", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err == nil {
		fmt.Fprintln(f, "line 1")
		fmt.Fprintln(f, "line 2")
		f.Close()
		f, _ = os.OpenFile("log.txt", os.O_APPEND|os.O_WRONLY, 0)
		fmt.Fprintln(f, "line 3")
		f.Close()
	}
	b, _ = os.ReadFile("log.txt")
	check("append", string(b) == "line 1\nline 2\nline 3\n", err, string(b))

	f, err = os.Open("log.txt")
	lines := 0
	if err == nil {
		s := bufio.NewScanner(f)
		for s.Scan() {
			lines++
		}
		f.Close()
	}
	check("bufio.Scanner", lines == 3, err, lines)

	f, err = os.Open("log.txt")
	var got string
	if err == nil {
		f.Seek(7, io.SeekStart)
		buf := make([]byte, 6)
		io.ReadFull(f, buf)
		at := make([]byte, 6)
		f.ReadAt(at, 14)
		got = string(buf) + "|" + string(at)
		f.Close()
	}
	check("Seek and ReadAt", got == "line 2|line 3", err, got)

	f, err = os.Create("rw.bin")
	if err == nil {
		f.Write([]byte("0123456789"))
		f.WriteAt([]byte("AB"), 3)
		f.Truncate(8)
		f.Close()
	}
	b, _ = os.ReadFile("rw.bin")
	check("WriteAt and Truncate", string(b) == "012AB567", err, string(b))

	entries, err := os.ReadDir(".")
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	check("ReadDir", err == nil && strings.Join(names, ",") == "a,log.txt,rw.bin", err, names)

	var walked []string
	err = filepath.WalkDir("/home/work", func(p string, d fs.DirEntry, err error) error {
		walked = append(walked, p)
		return err
	})
	check("WalkDir", err == nil && len(walked) == 6, err, walked)

	// In a folder of its own, so it does not matter what else is in the file system.
	os.MkdirAll("/home/globtest/src/hello", 0o755)
	os.WriteFile("/home/globtest/src/hello/main.go", []byte("package main\n"), 0o644)
	os.WriteFile("/home/globtest/src/hello/notes.txt", []byte("notes\n"), 0o644)
	matches, err := fs.Glob(os.DirFS("/home/globtest"), "src/*/*.go")
	check("os.DirFS and fs.Glob", err == nil && len(matches) == 1 && matches[0] == "src/hello/main.go", err, matches)
	os.RemoveAll("/home/globtest")

	err = os.Rename("a", "moved")
	_, err2 := os.Stat("moved/b/x.txt")
	check("Rename a directory with its contents", err == nil && err2 == nil, err, err2)

	tmp, err := os.CreateTemp("", "gocoder-*.txt")
	if err == nil {
		tmp.WriteString("temp")
		tmp.Close()
	}
	check("CreateTemp in "+os.TempDir(), err == nil && strings.HasPrefix(tmp.Name(), os.TempDir()), err)

	check("Chmod", os.Chmod("rw.bin", 0o600) == nil)
	fi, _ = os.Stat("rw.bin")
	check("mode after Chmod", fi != nil && fi.Mode().Perm() == 0o600, fi)

	os.WriteFile("old.txt", []byte("old"), 0o644)
	os.WriteFile("new.txt", []byte("new"), 0o644)
	err = os.Rename("new.txt", "old.txt")
	b, _ = os.ReadFile("old.txt")
	_, err2 = os.Stat("new.txt")
	check("Rename over an existing file", err == nil && string(b) == "new" && errors.Is(err2, fs.ErrNotExist), err, string(b))
	os.Remove("old.txt")

	err = os.Remove("moved")
	check("Remove non-empty dir fails", err != nil, err)
	check("RemoveAll", os.RemoveAll("moved") == nil)
	_, err = os.Stat("moved")
	check("gone after RemoveAll", errors.Is(err, fs.ErrNotExist), err)

	// Leave a file for the page to read after Go exits.
	os.MkdirAll("/home/out", 0o755)
	names = nil
	entries, _ = os.ReadDir("/home/work")
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	os.WriteFile("/home/out/result.txt", []byte(fmt.Sprintf("passed=%d failed=%d files=%v", passed, failed, names)), 0o644)

	fmt.Println("unicode: héllo, 世界 ✓")
	fmt.Printf("%d passed, %d failed\n", passed, failed)
}
