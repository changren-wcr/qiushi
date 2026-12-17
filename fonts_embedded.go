//go:build !skill

package main

import (
	_ "embed"

	"github.com/signintech/gopdf"
)

// Keep normal go builds self-contained, including on headless hosts.
//
//go:embed fonts/QiushiSerifSC-Regular.ttf
var serifFont []byte

//go:embed fonts/QiushiSansSC-Bold.ttf
var headingFont []byte

func addFonts(pdf *gopdf.GoPdf) error {
	if err := pdf.AddTTFFontData(bodyFace, serifFont); err != nil {
		return err
	}
	return pdf.AddTTFFontData(headingFace, headingFont)
}
