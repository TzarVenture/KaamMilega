package instant_work

import (
	_ "embed"

	"github.com/signintech/gopdf"
)

// Drawing the bill (receipt.go words it). The fonts are Noto Sans (SIL Open Font Licence, see
// fonts/OFL.txt), built into the program so ₹ prints and nothing is fetched while answering.

var (
	//go:embed fonts/NotoSans-Regular.ttf
	fontRegular []byte
	//go:embed fonts/NotoSans-Bold.ttf
	fontBold []byte
)

const (
	pdfLeft   = 56.0
	pdfRight  = 539.0 // A4 is 595 points wide
	pdfValueX = 200.0
)

// renderReceiptPDF draws r on one A4 page
func renderReceiptPDF(r receipt) ([]byte, error) {
	pdf := &gopdf.GoPdf{}
	pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})
	pdf.SetInfo(gopdf.PdfInfo{Title: r.Title + " " + r.Number, Author: "Kaam Milega", Creator: "Kaam Milega"})
	pdf.AddPage()
	if err := pdf.AddTTFFontData("regular", fontRegular); err != nil {
		return nil, err
	}
	if err := pdf.AddTTFFontData("bold", fontBold); err != nil {
		return nil, err
	}

	text := func(font string, size float64, grey uint8, x, y float64, s string) error {
		if err := pdf.SetFont(font, "", size); err != nil {
			return err
		}
		pdf.SetTextColor(grey, grey, grey)
		pdf.SetXY(x, y)
		return pdf.Cell(nil, s)
	}
	// rightText ends s at the right margin
	rightText := func(font string, size float64, y float64, s string) error {
		if err := pdf.SetFont(font, "", size); err != nil {
			return err
		}
		w, err := pdf.MeasureTextWidth(s)
		if err != nil {
			return err
		}
		return text(font, size, 20, pdfRight-w, y, s)
	}
	rule := func(y float64) {
		pdf.SetStrokeColor(210, 210, 210)
		pdf.SetLineWidth(0.8)
		pdf.Line(pdfLeft, y, pdfRight, y)
	}

	y := 64.0
	if err := text("bold", 22, 20, pdfLeft, y, "Kaam Milega"); err != nil {
		return nil, err
	}
	if err := rightText("bold", 13, y+6, r.Title); err != nil {
		return nil, err
	}
	y += 30
	if err := text("regular", 10, 110, pdfLeft, y, "Instant Milega booking"); err != nil {
		return nil, err
	}
	y += 26
	rule(y)
	y += 18

	for _, row := range r.Rows {
		if err := text("regular", 10.5, 110, pdfLeft, y, row.Label); err != nil {
			return nil, err
		}
		if err := text("regular", 10.5, 20, pdfValueX, y, row.Value); err != nil {
			return nil, err
		}
		y += 22
	}

	y += 6
	rule(y)
	y += 18
	if err := text("bold", 14, 20, pdfLeft, y, r.TotalLabel); err != nil {
		return nil, err
	}
	if err := rightText("bold", 14, y, r.Total); err != nil {
		return nil, err
	}
	y += 30
	rule(y)
	y += 22
	if err := text("regular", 9.5, 110, pdfLeft, y, r.Support); err != nil {
		return nil, err
	}
	return pdf.GetBytesPdfReturnErr()
}
