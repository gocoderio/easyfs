// Copyright 2020 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE-GO file.
//
// This file started as Go's testing/fstest/mapfs.go. easyfs's changes,
// which add writing, are under the Apache License 2.0 (see LICENSE).

package easyfs

import (
	"errors"
	"io"
	"io/fs"
	"path"
	"sort"
	"strings"
	"time"
)

// Do not import fmt in this package, this is meant to be a low-level package.

// A MapFS is a simple in-memory file system,
// represented as a map from path names (arguments to Open)
// to information about the files or directories they represent.
//
// Names use the forms fs.ValidPath accepts, such as "dir/file.txt".
// The methods that change the file system also accept a leading "/",
// which they drop.
//
// The map need not include parent directories for files contained
// in the map; those will be synthesized if needed.
// But a directory can still be included by setting the MapFile.Mode's ModeDir bit;
// this may be necessary for detailed control over the directory's FileInfo
// or to create an empty directory.
//
// File system operations read directly from the map,
// so that the file system can be changed by editing the map as needed.
// An implication is that file system operations must not run concurrently
// with changes to the map, which would be a race.
// Another implication is that opening or reading a directory requires
// iterating over the entire map, so a MapFS should typically be used with not more
// than a few hundred entries or directory reads.
type MapFS map[string]*MapFile

// A mapDir is a directory fs.File (so also an fs.ReadDirFile) open for reading.
type mapDir struct {
	path string
	mapFileInfo
	entry  []mapFileInfo
	offset int
}

// An OpenMapFile is a regular (non-directory) fs.File, open for reading and writing.
type OpenMapFile struct {
	path string
	mapFileInfo
	offset int64
}

// A mapFileInfo implements fs.FileInfo and fs.DirEntry for a given map file.
type mapFileInfo struct {
	name string
	f    *MapFile
}

// A MapFile describes a single file in a MapFS.
type MapFile struct {
	Data    []byte      // file content
	Mode    fs.FileMode // FileInfo.Mode
	ModTime time.Time   // FileInfo.ModTime
	Sys     any         // FileInfo.Sys
}

var _ fs.FS = MapFS(nil)
var _ fs.File = (*OpenMapFile)(nil)

// A FileWriter is an fs.File that can also be written to, such as the
// *OpenMapFile that Create returns.
type FileWriter interface {
	fs.File
	Write(b []byte) (int, error)
}

// ReadFile, Stat, ReadDir and Glob work on the map directly rather than
// through the io/fs helpers. That also lets them run under the yaegi Go
// interpreter, which cannot pass MapFS's own types back through those helpers.

// ReadFile reads the named file and returns a copy of its contents (fs.ReadFileFS).
func (fsys MapFS) ReadFile(name string) ([]byte, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	file, ok := f.(*OpenMapFile)
	if !ok {
		return nil, &fs.PathError{Op: "read", Path: name, Err: fs.ErrInvalid}
	}
	return append([]byte(nil), file.f.Data...), nil
}

// Stat returns a FileInfo describing the named file or directory (fs.StatFS).
func (fsys MapFS) Stat(name string) (fs.FileInfo, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	return f.Stat()
}

// ReadDir reads the named directory and returns its entries sorted by name (fs.ReadDirFS).
func (fsys MapFS) ReadDir(name string) ([]fs.DirEntry, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	dir, ok := f.(*mapDir)
	if !ok {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: errNotDir}
	}
	return dir.ReadDir(-1)
}

// Glob returns the names of all files and directories matching pattern,
// with the same results as fs.Glob (fs.GlobFS).
func (fsys MapFS) Glob(pattern string) ([]string, error) {
	if _, err := path.Match(pattern, ""); err != nil {
		return nil, err
	}
	if !strings.ContainsAny(pattern, `*?[\`) {
		if _, err := fsys.Stat(pattern); err != nil {
			return nil, nil
		}
		return []string{pattern}, nil
	}
	var matches []string
	for _, name := range fsys.names() {
		if ok, _ := path.Match(pattern, name); ok {
			matches = append(matches, name)
		}
	}
	// fs.Glob lists one directory level at a time, so sort the same way:
	// element by element, not as whole strings.
	sort.Slice(matches, func(i, j int) bool {
		a, b := strings.Split(matches[i], "/"), strings.Split(matches[j], "/")
		for k := 0; k < len(a) && k < len(b); k++ {
			if a[k] != b[k] {
				return a[k] < b[k]
			}
		}
		return len(a) < len(b)
	})
	return matches, nil
}

// names returns every file and directory name in the file system, including
// the synthesized parent directories, but not the root ".".
func (fsys MapFS) names() []string {
	seen := map[string]bool{}
	for name := range fsys {
		if name == "." || !fs.ValidPath(name) {
			continue
		}
		for n := name; n != "." && !seen[n]; n = path.Dir(n) {
			seen[n] = true
		}
	}
	list := make([]string, 0, len(seen))
	for name := range seen {
		list = append(list, name)
	}
	return list
}

type noSub struct {
	MapFS
}

func (noSub) Sub() {} // not the fs.SubFS signature

// Sub returns an fs.FS for the subtree rooted at dir (fs.SubFS).
func (fsys MapFS) Sub(dir string) (fs.FS, error) {
	return fs.Sub(noSub{fsys}, dir)
}

func (i mapFileInfo) Name() string               { return i.name }
func (i mapFileInfo) Size() int64                { return int64(len(i.f.Data)) }
func (i mapFileInfo) Mode() fs.FileMode          { return i.f.Mode }
func (i mapFileInfo) Type() fs.FileMode          { return i.f.Mode.Type() }
func (i mapFileInfo) ModTime() time.Time         { return i.f.ModTime }
func (i mapFileInfo) IsDir() bool                { return i.f.Mode&fs.ModeDir != 0 }
func (i mapFileInfo) Sys() any                   { return i.f.Sys }
func (i mapFileInfo) Info() (fs.FileInfo, error) { return i, nil }

// Stat returns a FileInfo describing the file.
func (f *OpenMapFile) Stat() (fs.FileInfo, error) { return &f.mapFileInfo, nil }

// Close does nothing: changes are made in the MapFS as they happen.
func (f *OpenMapFile) Close() error { return nil }

// Read reads from the current offset and moves the offset past what it read.
func (f *OpenMapFile) Read(b []byte) (int, error) {
	if f.offset >= int64(len(f.f.Data)) {
		return 0, io.EOF
	}
	if f.offset < 0 {
		return 0, &fs.PathError{Op: "read", Path: f.path, Err: fs.ErrInvalid}
	}

	n := copy(b, f.f.Data[f.offset:])
	f.offset += int64(n)
	return n, nil
}

// Write writes b at the current offset, growing the file as needed,
// and moves the offset past what it wrote.
func (f *OpenMapFile) Write(b []byte) (int, error) {
	if f.offset < 0 {
		return 0, &fs.PathError{Op: "write", Path: f.path, Err: fs.ErrInvalid}
	}
	if end := f.offset + int64(len(b)); end > int64(len(f.f.Data)) {
		f.f.Data = append(f.f.Data, make([]byte, end-int64(len(f.f.Data)))...)
	}
	n := copy(f.f.Data[f.offset:], b)
	f.offset += int64(n)
	return n, nil
}

// MapFile returns the MapFile that holds the file's contents.
func (f *OpenMapFile) MapFile() *MapFile {
	return f.mapFileInfo.f
}

// Name returns the file's base name, such as "file.txt" for "dir/file.txt".
func (f *OpenMapFile) Name() string {
	return f.mapFileInfo.name
}

// Seek sets the offset for the next Read or Write (io.Seeker).
func (f *OpenMapFile) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case 0:
		// offset += 0
	case 1:
		offset += f.offset
	case 2:
		offset += int64(len(f.f.Data))
	}
	if offset < 0 || offset > int64(len(f.f.Data)) {
		return 0, &fs.PathError{Op: "seek", Path: f.path, Err: fs.ErrInvalid}
	}
	f.offset = offset
	return offset, nil
}

// ReadAt reads from offset without changing the current offset (io.ReaderAt).
func (f *OpenMapFile) ReadAt(b []byte, offset int64) (int, error) {
	if offset < 0 || offset > int64(len(f.f.Data)) {
		return 0, &fs.PathError{Op: "read", Path: f.path, Err: fs.ErrInvalid}
	}
	n := copy(b, f.f.Data[offset:])
	if n < len(b) {
		return n, io.EOF
	}
	return n, nil
}

func (d *mapDir) Stat() (fs.FileInfo, error) { return &d.mapFileInfo, nil }
func (d *mapDir) Close() error               { return nil }
func (d *mapDir) Read(b []byte) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: d.path, Err: fs.ErrInvalid}
}

func (d *mapDir) ReadDir(count int) ([]fs.DirEntry, error) {
	n := len(d.entry) - d.offset
	if n == 0 && count > 0 {
		return nil, io.EOF
	}
	if count > 0 && n > count {
		n = count
	}
	list := make([]fs.DirEntry, n)
	for i := range list {
		list[i] = d.entry[d.offset+i] // a copy: yaegi gets pointers into slices wrong
	}
	d.offset += n
	return list, nil
}

// The functions below add writing to MapFS. Their errors are *fs.PathError values.

// errNotEmpty is the error Remove returns for a directory that still has files in it.
var errNotEmpty = errors.New("directory not empty")

// errNotDir is the error ReadDir returns for a file.
var errNotDir = errors.New("not a directory")

// clean returns name in the form the map uses: without a leading "/".
// It returns an error for a name that is empty, the root ("." or "/")
// or not valid by fs.ValidPath (such as "a//b" or "../a").
func clean(op, name string) (string, error) {
	name = strings.TrimPrefix(name, "/")
	if name == "" || name == "." || !fs.ValidPath(name) {
		return "", &fs.PathError{Op: op, Path: name, Err: fs.ErrInvalid}
	}
	return name, nil
}

// stat reports whether name exists, as a file or a directory, and returns its FileInfo if so.
func (fsys MapFS) stat(name string) (fs.FileInfo, bool) {
	info, err := fsys.Stat(name)
	return info, err == nil
}

// Mkdir creates a directory, like os.Mkdir. It fails if name already exists.
// perm is not used: directories get fs.ModeDir. Parent directories need not exist.
func (fsys MapFS) Mkdir(name string, perm fs.FileMode) error {
	name, err := clean("mkdir", name)
	if err != nil {
		return err
	}
	if _, ok := fsys.stat(name); ok {
		return &fs.PathError{Op: "mkdir", Path: name, Err: fs.ErrExist}
	}
	fsys[name] = &MapFile{Mode: fs.ModeDir, ModTime: time.Now()}
	return nil
}

// Remove removes the named file or empty directory, like os.Remove.
func (fsys MapFS) Remove(name string) error {
	name, err := clean("remove", name)
	if err != nil {
		return err
	}
	info, ok := fsys.stat(name)
	if !ok {
		return &fs.PathError{Op: "remove", Path: name, Err: fs.ErrNotExist}
	}
	if info.IsDir() {
		if entries, _ := fsys.ReadDir(name); len(entries) > 0 {
			return &fs.PathError{Op: "remove", Path: name, Err: errNotEmpty}
		}
	}
	delete(fsys, name)
	return nil
}

// Rename renames (moves) oldname to newname, like os.Rename.
// If newname is an existing file, Rename replaces it.
// Renaming a directory moves everything in it; newname must not exist,
// and must not be inside oldname.
func (fsys MapFS) Rename(oldname, newname string) error {
	oldname, err := clean("rename", oldname)
	if err != nil {
		return err
	}
	newname, err = clean("rename", newname)
	if err != nil {
		return err
	}
	info, ok := fsys.stat(oldname)
	if !ok {
		return &fs.PathError{Op: "rename", Path: oldname, Err: fs.ErrNotExist}
	}
	if oldname == newname {
		return nil
	}
	newInfo, newExists := fsys.stat(newname)

	if !info.IsDir() {
		if newExists && newInfo.IsDir() {
			return &fs.PathError{Op: "rename", Path: newname, Err: fs.ErrExist}
		}
		fsys[newname] = fsys[oldname]
		delete(fsys, oldname)
		return nil
	}

	// A directory: move it and every name under it.
	if newExists {
		return &fs.PathError{Op: "rename", Path: newname, Err: fs.ErrExist}
	}
	if strings.HasPrefix(newname, oldname+"/") {
		return &fs.PathError{Op: "rename", Path: newname, Err: fs.ErrInvalid}
	}
	var moving []string
	for name := range fsys {
		if name == oldname || strings.HasPrefix(name, oldname+"/") {
			moving = append(moving, name)
		}
	}
	for _, name := range moving {
		fsys[newname+name[len(oldname):]] = fsys[name]
		delete(fsys, name)
	}
	return nil
}

// Copy copies the file src to dst, replacing dst if it is a file.
// The copy is independent: changing one does not change the other.
func (fsys MapFS) Copy(dst, src string) error {
	src, err := clean("copy", src)
	if err != nil {
		return err
	}
	dst, err = clean("copy", dst)
	if err != nil {
		return err
	}
	srcFile := fsys[src]
	if srcFile == nil || srcFile.Mode.IsDir() {
		return &fs.PathError{Op: "copy", Path: src, Err: fs.ErrNotExist}
	}
	if info, ok := fsys.stat(dst); ok && info.IsDir() {
		return &fs.PathError{Op: "copy", Path: dst, Err: fs.ErrExist}
	}
	copied := *srcFile
	copied.Data = append([]byte(nil), srcFile.Data...)
	fsys[dst] = &copied
	return nil
}

// WriteFile writes data to the named file, replacing it if it exists, with mode perm.
// Parent directories need not exist.
func (fsys MapFS) WriteFile(name string, data []byte, perm fs.FileMode) error {
	name, err := clean("write", name)
	if err != nil {
		return err
	}
	if info, ok := fsys.stat(name); ok && info.IsDir() {
		return &fs.PathError{Op: "write", Path: name, Err: fs.ErrExist}
	}
	fsys[name] = &MapFile{
		Data:    data,
		Mode:    perm,
		ModTime: time.Now(),
	}
	return nil
}

// Create creates the named file, or empties it if it exists, and opens it
// for reading and writing, like os.Create. The file gets mode 0666.
// The returned file is an *OpenMapFile, which is also a FileWriter.
func (fsys MapFS) Create(name string) (fs.File, error) {
	name, err := clean("create", name)
	if err != nil {
		return nil, err
	}
	if info, ok := fsys.stat(name); ok && info.IsDir() {
		return nil, &fs.PathError{Op: "create", Path: name, Err: fs.ErrExist}
	}
	fsys[name] = &MapFile{
		Data:    []byte{},
		Mode:    0666,
		ModTime: time.Now(),
	}
	return &OpenMapFile{name, mapFileInfo{path.Base(name), fsys[name]}, 0}, nil
}

// Open opens the named file.
func (fsys MapFS) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	file, _ := fsys[name]
	if file != nil && file.Mode&fs.ModeDir == 0 {
		// Ordinary file
		return &OpenMapFile{name, mapFileInfo{path.Base(name), file}, 0}, nil
	}

	// Directory, possibly synthesized.
	// Note that file can be nil here: the map need not contain explicit parent directories for all its files.
	// But file can also be non-nil, in case the user wants to set metadata for the directory explicitly.
	// Either way, we need to construct the list of children of this directory.
	var list []mapFileInfo
	var elem string
	var need = make(map[string]bool)
	if name == "." {
		elem = "."
		for fname, f := range fsys {
			i := strings.Index(fname, "/")
			if i < 0 {
				if fname != "." {
					list = append(list, mapFileInfo{fname, f})
				}
			} else {
				need[fname[:i]] = true
			}
		}
	} else {
		elem = name[strings.LastIndex(name, "/")+1:]
		prefix := name + "/"
		for fname, f := range fsys {
			if strings.HasPrefix(fname, prefix) {
				felem := fname[len(prefix):]
				i := strings.Index(felem, "/")
				if i < 0 {
					list = append(list, mapFileInfo{felem, f})
				} else {
					need[fname[len(prefix):len(prefix)+i]] = true
				}
			}
		}
		// If the directory name is not in the map,
		// and there are no children of the name in the map,
		// then the directory is treated as not existing.
		if file == nil && list == nil && len(need) == 0 {
			return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
		}
	}
	for _, fi := range list {
		delete(need, fi.name)
	}
	for name := range need {
		list = append(list, mapFileInfo{name, &MapFile{Mode: fs.ModeDir}})
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].name < list[j].name
	})
	if file == nil {
		file = &MapFile{Mode: fs.ModeDir}
	}
	return &mapDir{name, mapFileInfo{elem, file}, list, 0}, nil
}
