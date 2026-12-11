// Writes a file to an in-memory file system and reads it back.
package main

import (
	"fmt"
	"io/fs"

	"github.com/gocoderio/easyfs"
)

func main() {
	fsys := easyfs.MapFS{}
	if err := fsys.WriteFile("hello.txt", []byte("Hello, world!"), 0o644); err != nil {
		panic(err)
	}

	data, err := fs.ReadFile(fsys, "hello.txt")
	if err != nil {
		panic(err)
	}
	fmt.Println(string(data))
}
