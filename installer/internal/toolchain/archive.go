package toolchain

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

type archiveLayout int

const (
	wrapped archiveLayout = iota // Java and Android archives have a parent directory.
	flat                         // PowerShell archives place pwsh at the root.
)

// Only write new regular files to the private staging directory. Never
// recreate links or infer a layout from untrusted filenames.
func extract(ctx context.Context, f *os.File, dest string, isTar bool, layout archiveLayout) error {
	remaining := int64(1 << 30)
	write := func(name string, mode fs.FileMode, src io.Reader) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !mode.IsRegular() || !fs.ValidPath(name) || strings.ContainsAny(name, "\\:") {
			return errors.New("invalid path or file type in tool archive")
		}
		rel := name
		if layout == wrapped {
			_, rel, _ = strings.Cut(name, "/")
		}
		if rel == "." || !filepath.IsLocal(rel) {
			return errors.New("unexpected layout in tool archive")
		}
		path := filepath.Join(dest, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600|mode&0100)
		if err != nil {
			return err
		}
		n, err := io.Copy(out, io.LimitReader(src, remaining+1))
		closeErr := out.Close()
		if err != nil {
			return err
		}
		remaining -= n
		if remaining < 0 {
			return errors.New("expanded tool archive exceeds size limit")
		}
		return closeErr
	}
	if isTar {
		reader, err := gzip.NewReader(f)
		if err != nil {
			return err
		}
		defer reader.Close()
		tr := tar.NewReader(reader)
		for {
			h, err := tr.Next()
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return err
			}
			// Temurin can include symlinks between duplicated license files.
			if h.Typeflag == tar.TypeDir || h.Typeflag == tar.TypeSymlink || h.Typeflag == tar.TypeLink {
				continue
			}
			if err := write(h.Name, h.FileInfo().Mode(), tr); err != nil {
				return err
			}
		}
	}
	stat, err := f.Stat()
	if err != nil {
		return err
	}
	zr, err := zip.NewReader(f, stat.Size())
	if err != nil {
		return err
	}
	for _, entry := range zr.File {
		if entry.Mode().IsDir() {
			continue
		}
		reader, err := entry.Open()
		if err != nil {
			return err
		}
		err = write(entry.Name, entry.Mode(), reader)
		reader.Close()
		if err != nil {
			return err
		}
	}
	return nil
}
