package invoice

import "github.com/smartmeter/backend/internal/models"

// InvoiceView is a stored invoice enriched with the meter's location names for
// display. The embedded models.Invoice carries the full charge breakdown; its
// UserID/SiteID fields stay out of JSON (json:"-") and exist only for scoping.
type InvoiceView struct {
	models.Invoice
	SerialNumber string  `db:"serial_number" json:"serial_number"`
	BuildingName *string `db:"building_name" json:"building_name,omitempty"`
	SiteName     *string `db:"site_name"     json:"site_name,omitempty"`
	CityName     *string `db:"city_name"     json:"city_name,omitempty"`
}
