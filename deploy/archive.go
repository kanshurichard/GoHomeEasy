//go:build ignore

// Archive normalized files so timestamps and the local tar implementation do
// not change the pinned installer hash on repeated builds of the same release.
package main

import (
	"archive/tar"
	"compress/gzip"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}
func main() {
	out, err := os.Create(os.Args[2])
	check(err)
	gz := gzip.NewWriter(out)
	tw := tar.NewWriter(gz)
	root := os.Args[1]
	check(filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !d.Type().IsRegular() {
			return os.ErrInvalid
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		name, err := filepath.Rel(filepath.Dir(root), path)
		if err != nil {
			return err
		}
		mode := int64(0644)
		if d.Name() == "gohomeeasy" || d.Name() == "install.sh" {
			mode = 0755
		}
		if err = tw.WriteHeader(&tar.Header{Name: filepath.ToSlash(name), Size: info.Size(), Mode: mode, Typeflag: tar.TypeReg}); err != nil {
			return err
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(tw, f)
		return err
	}))
	check(tw.Close())
	check(gz.Close())
	check(out.Close())
}
