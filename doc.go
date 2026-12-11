// Package easyfs is a writable in-memory file system.
//
// A MapFS holds files in a map from path names to their contents. It
// implements fs.FS (and fs.ReadFileFS, fs.ReadDirFS, fs.StatFS, fs.GlobFS
// and fs.SubFS), so it works with fs.ReadFile, fs.WalkDir, template.ParseFS
// and anything else that takes an fs.FS, and it adds methods to change it:
// WriteFile, Create, Mkdir, Remove, Rename and Copy.
//
// Parent directories need not exist: writing "a/b/c.txt" makes "a" and
// "a/b" appear as directories.
//
// MapFS started as Go's testing/fstest.MapFS. Like it, a MapFS is not safe
// for concurrent use.
//
// For Go programs running in a web browser, the repository also has
// js/easyfs.js, which gives Go's os package an in-memory file system there.
package easyfs
