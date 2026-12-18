package labplasmids

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	"github.com/phpdave11/gofpdf"
	"github.com/skip2/go-qrcode"
	plasmids "lab-plasmids/internal/plasmids"
)

const (
	pageW   = 210.0
	pageH   = 297.0
	cols    = 3
	rows    = 8
	marginX = 10.0
	marginY = 12.0
	gapX    = 3.0
	gapY    = 3.0
	padding = 2.0

	textMinWidth  = 30.0
	titleFontSize = 11.0
	lineFontSize  = 9.0
	titleLeading  = 4.8
	lineLeading   = 4.2
)

func makeLabelPDF(p plasmids.Plasmid, copies int, path string) error {
	return makeLabelPDFContext(context.Background(), p, copies, path)
}

func makeLabelPDFContext(ctx context.Context, p plasmids.Plasmid, copies int, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if copies <= 0 {
		return fmt.Errorf("copies must be > 0")
	}
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetTitle("Plasmid Labels", false)
	pdf.SetFont("Helvetica", "", 9)

	png, err := qrcode.Encode(fmt.Sprintf("plasmid:%d", p.ID), qrcode.Medium, 128)
	if err != nil {
		return err
	}
	imgOpt := gofpdf.ImageOptions{ImageType: "PNG", ReadDpi: true}
	pdf.RegisterImageOptionsReader("qr", imgOpt, bytes.NewReader(png))
	if err := pdf.Error(); err != nil {
		return err
	}

	perPage := cols * rows
	labelW := (pageW - 2*marginX - float64(cols-1)*gapX) / float64(cols)
	labelH := (pageH - 2*marginY - float64(rows-1)*gapY) / float64(rows)
	for i := 0; i < copies; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if i%perPage == 0 {
			pdf.AddPage()
		}
		idxOnPage := i % perPage
		r := idxOnPage / cols
		c := idxOnPage % cols
		x := marginX + float64(c)*(labelW+gapX)
		y := marginY + float64(r)*(labelH+gapY)
		drawLabel(pdf, x, y, labelW, labelH, imgOpt, p)
	}
	return plasmids.WriteFileAtomically(ctx, path, func(w io.Writer) error {
		return pdf.Output(w)
	})
}

func drawLabel(pdf *gofpdf.Fpdf, x, y, w, h float64, imgOpt gofpdf.ImageOptions, p plasmids.Plasmid) {
	pdf.SetLineWidth(0.2)
	pdf.Rect(x, y, w, h, "D")
	qrSize := h - 2*padding
	if qrSize < 10 {
		qrSize = 10
	}
	textW := w - (padding + qrSize + padding + padding)
	if textW < textMinWidth {
		qrSize = w - (padding + textMinWidth + padding + padding)
		if qrSize < 10 {
			qrSize = 10
		}
		textW = w - (padding + qrSize + padding + padding)
	}
	qrX := x + w - padding - qrSize
	qrY := y + (h-qrSize)/2
	pdf.ImageOptions("qr", qrX, qrY, qrSize, qrSize, false, imgOpt, 0, "")
	tx, ty := x+padding, y+padding
	pdf.SetFont("Helvetica", "", titleFontSize)
	title := stripCtl(p.Name)
	if p.Vector != "" {
		title += " [" + stripCtl(p.Vector) + "]"
	}
	ty = multiCellAt(pdf, tx, ty, textW, titleLeading, title)
	pdf.SetFont("Helvetica", "", lineFontSize)
	if p.Insert != "" {
		ty = multiCellAt(pdf, tx, ty, textW, lineLeading, "Insert: "+stripCtl(p.Insert))
	}
	if p.BactSel != "" {
		ty = multiCellAt(pdf, tx, ty, textW, lineLeading, "Res: "+stripCtl(p.BactSel))
	}
	if p.Location != "" {
		ty = multiCellAt(pdf, tx, ty, textW, lineLeading, "Loc: "+stripCtl(p.Location))
	}
	if p.AcquiredOn != "" {
		ty = multiCellAt(pdf, tx, ty, textW, lineLeading, "Acq: "+stripCtl(p.AcquiredOn))
	}
	_ = multiCellAt(pdf, tx, ty, textW, lineLeading, fmt.Sprintf("ID: %d  %s %s", p.ID, trimFloat(p.Stock), p.Unit))
}

func multiCellAt(pdf *gofpdf.Fpdf, x, y, width, lineHeight float64, text string) float64 {
	pdf.SetXY(x, y)
	pdf.MultiCell(width, lineHeight, text, "", "L", false)
	return pdf.GetY()
}

func stripCtl(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r == '\n' || r == '\r' || r >= 0x20 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func showLabelsDialog(w fyne.Window, p plasmids.Plasmid) {
	copies := widget.NewEntry()
	copies.SetText("1")
	form := &widget.Form{Items: []*widget.FormItem{widget.NewFormItem("Copies", copies)}}
	dialog.NewCustomConfirm("Print labels", "Generate", "Cancel", form, func(ok bool) {
		if !ok {
			return
		}
		n, err := strconv.Atoi(strings.TrimSpace(copies.Text))
		if err != nil || n <= 0 {
			errDlg(w, fmt.Errorf("copies must be an integer ≥ 1"))
			return
		}
		chooseOutputPath(w, ".pdf", func(path string) {
			runCancellableTask(w, "Generating labels", func(ctx context.Context) (string, error) {
				if err := makeLabelPDFContext(ctx, p, n, path); err != nil {
					return "", err
				}
				return "Saved: " + path, nil
			}, nil)
		})
	}, w).Show()
}
