// Package pdfgen renders server-side PDF documents. The only document today is
// the premium consumption report; a Unicode TTF is embedded so Turkish
// characters render correctly regardless of the host's installed fonts.
package pdfgen

import (
	"bytes"
	_ "embed"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
)

//go:embed fonts/DejaVuSans.ttf
var unicodeFont []byte

const fontFamily = "DejaVu"

// RGB is a simple colour triple for the accent.
type RGB struct{ R, G, B int }

// ReportRow is one period bucket in the report table.
type ReportRow struct {
	Label string
	Value float64
	Cost  float64
}

// ReportData is everything the consumption report needs. Money is rendered with
// the "TL" suffix (not the ₺ glyph) to stay font-independent.
type ReportData struct {
	MeterSerial  string
	UtilityLabel string
	Location     string
	PeriodLabel  string
	Unit         string
	Total        float64
	Cost         float64
	Peak         float64
	Average      float64
	Accent       RGB
	GeneratedAt  time.Time
	Rows         []ReportRow
}

// ConsumptionReport renders the report to PDF bytes.
func ConsumptionReport(d ReportData) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(18, 18, 18)
	pdf.SetAutoPageBreak(true, 18)
	pdf.AddUTF8FontFromBytes(fontFamily, "", unicodeFont)
	pdf.AddPage()

	const contentW = 174.0 // A4 width (210) minus 2*18 margins

	ink := func() { pdf.SetTextColor(12, 19, 34) }
	muted := func() { pdf.SetTextColor(90, 100, 114) }

	// --- Header ---
	pdf.SetFont(fontFamily, "", 22)
	ink()
	pdf.CellFormat(contentW, 11, "Tüketim Raporu", "", 1, "L", false, 0, "")
	pdf.SetFont(fontFamily, "", 10)
	muted()
	pdf.CellFormat(contentW, 6, "SmartMeter · "+d.UtilityLabel, "", 1, "L", false, 0, "")

	// Accent underline.
	pdf.Ln(2)
	pdf.SetFillColor(d.Accent.R, d.Accent.G, d.Accent.B)
	y := pdf.GetY()
	pdf.Rect(18, y, contentW, 1.1, "F")
	pdf.Ln(6)

	// --- Meta block ---
	meta := [][2]string{
		{"Sayaç", d.MeterSerial},
		{"Dönem", d.PeriodLabel},
		{"Konum", or(d.Location, "—")},
		{"Oluşturulma", d.GeneratedAt.Format("02.01.2006 15:04")},
	}
	pdf.SetFont(fontFamily, "", 10)
	for _, m := range meta {
		muted()
		pdf.CellFormat(34, 6.5, m[0], "", 0, "L", false, 0, "")
		ink()
		pdf.CellFormat(contentW-34, 6.5, m[1], "", 1, "L", false, 0, "")
	}
	pdf.Ln(4)

	// --- Summary cards ---
	cards := [][2]string{
		{"Dönem toplamı", fmt.Sprintf("%s %s", trNum(d.Total, 1), d.Unit)},
		{"Tahmini maliyet", trNum(d.Cost, 2) + " TL"},
		{"En yüksek dilim", fmt.Sprintf("%s %s", trNum(d.Peak, 3), d.Unit)},
		{"Ortalama dilim", fmt.Sprintf("%s %s", trNum(d.Average, 3), d.Unit)},
	}
	const gap = 4.0
	cardW := (contentW - gap*3) / 4
	startX := 18.0
	top := pdf.GetY()
	for i, c := range cards {
		x := startX + float64(i)*(cardW+gap)
		pdf.SetDrawColor(227, 231, 236)
		pdf.SetLineWidth(0.2)
		pdf.Rect(x, top, cardW, 20, "D")
		pdf.SetXY(x+3, top+3.5)
		muted()
		pdf.SetFont(fontFamily, "", 7.5)
		pdf.CellFormat(cardW-6, 4, strings.ToUpper(c[0]), "", 2, "L", false, 0, "")
		pdf.SetXY(x+3, top+10)
		pdf.SetFont(fontFamily, "", 12)
		if i == 1 {
			pdf.SetTextColor(d.Accent.R, d.Accent.G, d.Accent.B)
		} else {
			ink()
		}
		pdf.CellFormat(cardW-6, 6, c[1], "", 0, "L", false, 0, "")
	}
	pdf.SetY(top + 20 + 8)

	// --- Table ---
	pdf.SetFont(fontFamily, "", 9)
	pdf.SetFillColor(238, 241, 245)
	ink()
	colDate, colVal := contentW*0.5, contentW*0.25
	colCost := contentW - colDate - colVal
	pdf.CellFormat(colDate, 8, "  Dönem", "", 0, "L", true, 0, "")
	pdf.CellFormat(colVal, 8, "Tüketim ("+d.Unit+")", "", 0, "R", true, 0, "")
	pdf.CellFormat(colCost, 8, "Maliyet (TL)  ", "", 1, "R", true, 0, "")

	pdf.SetDrawColor(238, 241, 245)
	for i, r := range d.Rows {
		fill := i%2 == 1
		if fill {
			pdf.SetFillColor(248, 250, 252)
		}
		ink()
		pdf.CellFormat(colDate, 7, "  "+r.Label, "", 0, "L", fill, 0, "")
		pdf.CellFormat(colVal, 7, trNum(r.Value, 3), "", 0, "R", fill, 0, "")
		pdf.CellFormat(colCost, 7, trNum(r.Cost, 2)+"  ", "", 1, "R", fill, 0, "")
	}

	// --- Footer ---
	pdf.SetY(-15)
	pdf.SetFont(fontFamily, "", 7.5)
	muted()
	pdf.CellFormat(contentW, 5,
		"Bu rapor SmartMeter tarafından otomatik üretilmiştir · Tarifeler demo amaçlıdır · KVKK uyumlu",
		"", 0, "C", false, 0, "")

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, fmt.Errorf("pdfgen: output: %w", err)
	}
	return buf.Bytes(), nil
}

func or(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}

// trNum formats a number with Turkish grouping (1.234,56).
func trNum(v float64, dec int) string {
	s := strconv.FormatFloat(v, 'f', dec, 64)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")

	intPart, fracPart := s, ""
	if i := strings.IndexByte(s, '.'); i >= 0 {
		intPart, fracPart = s[:i], s[i+1:]
	}

	var grouped strings.Builder
	for i, digit := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			grouped.WriteByte('.')
		}
		grouped.WriteRune(digit)
	}

	out := grouped.String()
	if fracPart != "" {
		out += "," + fracPart
	}
	if neg {
		out = "-" + out
	}
	return out
}
