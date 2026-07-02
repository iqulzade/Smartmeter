package pdfgen

import (
	"testing"
	"time"
)

func TestTrNum(t *testing.T) {
	cases := []struct {
		v    float64
		dec  int
		want string
	}{
		{0, 2, "0,00"},
		{1234.5, 1, "1.234,5"},
		{1234567.89, 2, "1.234.567,89"},
		{-2532.68, 2, "-2.532,68"},
		{45, 0, "45"},
		{864.821, 3, "864,821"},
	}
	for _, c := range cases {
		if got := trNum(c.v, c.dec); got != c.want {
			t.Errorf("trNum(%v,%d)=%q want %q", c.v, c.dec, got, c.want)
		}
	}
}

func TestConsumptionReport(t *testing.T) {
	data := ReportData{
		MeterSerial:  "ELE-000123",
		UtilityLabel: "Elektrik",
		Location:     "Yıldız Konutları · İstanbul",
		PeriodLabel:  "Son 12 ay",
		Unit:         "kWh",
		Total:        9876.5,
		Cost:         27092.4,
		Peak:         864.821,
		Average:      731.2,
		Accent:       RGB{232, 147, 12},
		GeneratedAt:  time.Date(2026, 7, 2, 9, 0, 0, 0, time.UTC),
		Rows: []ReportRow{
			{Label: "Haziran 2026", Value: 731.25, Cost: 1755.0},
			{Label: "Mayıs 2026", Value: 864.821, Cost: 2075.57},
		},
	}
	out, err := ConsumptionReport(data)
	if err != nil {
		t.Fatalf("ConsumptionReport: %v", err)
	}
	if len(out) < 1000 {
		t.Fatalf("PDF too small: %d bytes", len(out))
	}
	// PDF magic header.
	if string(out[:5]) != "%PDF-" {
		t.Fatalf("output is not a PDF: %q", out[:5])
	}
}
