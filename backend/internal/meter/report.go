package meter

import (
	"fmt"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/smartmeter/backend/internal/models"
	"github.com/smartmeter/backend/internal/platform/pdfgen"
	"github.com/smartmeter/backend/internal/platform/web"
)

// Report godoc
// @Summary      Download a consumption report (PDF, Premium)
// @Tags         meter
// @Produce      application/pdf
// @Security     BearerAuth
// @Param        id    path  string true  "Meter ID"
// @Param        range query string false "day | week | month | year (default year)"
// @Success      200 {file} binary
// @Failure      403 {object} web.ErrorResponse
// @Router       /meters/{id}/report.pdf [get]
func (h *Handler) Report(c *fiber.Ctx) error {
	m, ok := h.ownedMeter(c)
	if !ok {
		return nil
	}
	ctx := c.UserContext()
	rng := c.Query("range", "year")

	_, _, _, points, err := h.svc.SeriesByRange(ctx, m.ID, rng)
	if err != nil {
		return web.ServerError(c, h.log, err)
	}

	var total, peak float64
	for _, p := range points {
		total += p.Value
		if p.Value > peak {
			peak = p.Value
		}
	}
	avg := 0.0
	if len(points) > 0 {
		avg = total / float64(len(points))
	}
	unitPrice := m.UtilityType.UnitPrice()

	rows := make([]pdfgen.ReportRow, 0, len(points))
	for _, p := range points {
		rows = append(rows, pdfgen.ReportRow{
			Label: reportRowLabel(rng, p.Bucket),
			Value: p.Value,
			Cost:  p.Value * unitPrice,
		})
	}

	data := pdfgen.ReportData{
		MeterSerial:  m.SerialNumber,
		UtilityLabel: utilityLabel(m.UtilityType),
		Location:     h.svc.Location(ctx, m.ID),
		PeriodLabel:  periodLabel(rng),
		Unit:         m.UtilityType.Unit(),
		Total:        total,
		Cost:         total * unitPrice,
		Peak:         peak,
		Average:      avg,
		Accent:       utilityAccent(m.UtilityType),
		GeneratedAt:  time.Now(),
		Rows:         rows,
	}

	pdf, err := pdfgen.ConsumptionReport(data)
	if err != nil {
		return web.ServerError(c, h.log, err)
	}

	if m.UserID != nil {
		h.audit.Record(ctx, *m.UserID, "report_export", "meter", "PDF rapor: "+m.SerialNumber, c.IP())
	}
	c.Set("Content-Type", "application/pdf")
	c.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="rapor-%s-%s.pdf"`, m.SerialNumber, rng))
	return c.Send(pdf)
}

func utilityLabel(u models.UtilityType) string {
	switch u {
	case models.UtilityElectricity:
		return "Elektrik"
	case models.UtilityWater:
		return "Su"
	case models.UtilityNaturalGas:
		return "Doğalgaz"
	default:
		return "Sayaç"
	}
}

func utilityAccent(u models.UtilityType) pdfgen.RGB {
	switch u {
	case models.UtilityElectricity:
		return pdfgen.RGB{R: 232, G: 147, B: 12}
	case models.UtilityWater:
		return pdfgen.RGB{R: 14, G: 165, B: 164}
	case models.UtilityNaturalGas:
		return pdfgen.RGB{R: 236, G: 91, B: 46}
	default:
		return pdfgen.RGB{R: 12, G: 19, B: 34}
	}
}

func periodLabel(rng string) string {
	switch rng {
	case "day":
		return "Son 24 saat"
	case "week":
		return "Son 7 gün"
	case "month":
		return "Son 30 gün"
	default:
		return "Son 12 ay"
	}
}

var trMonthShort = [...]string{
	"", "Oca", "Şub", "Mar", "Nis", "May", "Haz", "Tem", "Ağu", "Eyl", "Eki", "Kas", "Ara",
}

func reportRowLabel(rng string, t time.Time) string {
	switch rng {
	case "day":
		return t.Format("15:04")
	case "year":
		return fmt.Sprintf("%s %d", trMonthShort[int(t.Month())], t.Year())
	default:
		return t.Format("02.01.2006")
	}
}
