//go:build skill

package main

import (
	"os"
	"path/filepath"

	"github.com/signintech/gopdf"
)

// Each executable lives in scripts/ beside the same two fonts. Resolve them
// from the executable so Agents can use any working directory for downloads.
func addFonts(pdf *gopdf.GoPdf) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dir := filepath.Dir(exe)
	if err := pdf.AddTTFFont(bodyFace, filepath.Join(dir, bodyFace+".ttf")); err != nil {
		return err
	}
	return pdf.AddTTFFont(headingFace, filepath.Join(dir, headingFace+".ttf"))
}
