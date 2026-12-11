package easyfs_test

import (
	"fmt"
	"io/fs"

	"github.com/gocoderio/easyfs"
)

func Example() {
	fsys := easyfs.MapFS{}
	fsys.WriteFile("notes/hello.txt", []byte("Hello, world!"), 0o644)
	fsys.WriteFile("notes/todo.txt", []byte("write more"), 0o644)

	data, _ := fs.ReadFile(fsys, "notes/hello.txt")
	fmt.Println(string(data))

	fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		fmt.Println(name, d.IsDir())
		return nil
	})
	// Output:
	// Hello, world!
	// . true
	// notes true
	// notes/hello.txt false
	// notes/todo.txt false
}
