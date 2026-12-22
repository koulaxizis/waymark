// Package samples holds two small presentations for testing on real machines
// (Proposal 16, point 3), so every test uses the same material: a .pptx with
// speaker notes, a missing font ("Waymark Test Sans"), a hidden slide and an
// embedded H.264 video, and a PDF of five pages. They are made by
// scripts/make-samples.py.
package samples

import (
	"embed"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

//go:embed files/*
var files embed.FS

// Names lists the sample files.
func Names() []string {
	ents, _ := fs.ReadDir(files, "files")
	var out []string
	for _, e := range ents {
		out = append(out, e.Name())
	}
	return out
}

// CopyTo writes the samples into dir and returns the names it wrote. A file
// that is already there is left as it is.
func CopyTo(dir string) ([]string, error) {
	var wrote []string
	for _, n := range Names() {
		dst := filepath.Join(dir, n)
		if _, err := os.Stat(dst); err == nil {
			continue
		} else if !errors.Is(err, fs.ErrNotExist) {
			return wrote, err
		}
		b, err := files.ReadFile("files/" + n)
		if err != nil {
			return wrote, err
		}
		if err := os.WriteFile(dst, b, 0o644); err != nil {
			return wrote, err
		}
		wrote = append(wrote, n)
	}
	return wrote, nil
}
