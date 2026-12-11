//go:build js && wasm

// An example Go program that uses files in the browser through easyfs.js.
package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	// The page wrote this file before the program started.
	poem, err := os.ReadFile("/home/poem.txt")
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	fmt.Printf("The poem has %d lines.\n", strings.Count(string(poem), "\n"))

	// Write some files, then list everything under /home.
	os.MkdirAll("/home/words", 0o755)
	for _, w := range strings.Fields(string(poem)) {
		w = strings.ToLower(strings.Trim(w, ".,"))
		f, _ := os.OpenFile("/home/words/"+w[:1]+".txt", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		fmt.Fprintln(f, w)
		f.Close()
	}
	filepath.WalkDir("/home", func(path string, d fs.DirEntry, err error) error {
		if !d.IsDir() {
			info, _ := d.Info()
			fmt.Printf("%-24s %3d bytes\n", path, info.Size())
		}
		return nil
	})
}
