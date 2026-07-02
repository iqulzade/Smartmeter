package meter

import (
	"time"

	"github.com/google/uuid"
	"github.com/smartmeter/backend/internal/models"
)

// MeterView is a meter enriched with its location names for listing.
type MeterView struct {
	ID                uuid.UUID          `db:"id"                json:"id"`
	SerialNumber      string             `db:"serial_number"     json:"serial_number"`
	UtilityType       models.UtilityType `db:"utility_type"      json:"utility_type"`
	Unit              string             `db:"-"                  json:"unit"`
	IsSmart           bool               `db:"is_smart"           json:"is_smart"`
	OwnershipVerified bool               `db:"ownership_verified" json:"ownership_verified"`
	Manufacturer      *string            `db:"manufacturer"      json:"manufacturer,omitempty"`
	InstallationDate  *time.Time         `db:"installation_date" json:"installation_date,omitempty"`
	BuildingName      *string            `db:"building_name"     json:"building_name,omitempty"`
	SiteName          *string            `db:"site_name"         json:"site_name,omitempty"`
	DistrictName      *string            `db:"district_name"     json:"district_name,omitempty"`
	CityName          *string            `db:"city_name"         json:"city_name,omitempty"`
}

// VerifyOwnershipRequest is the body for E-Devlet ownership verification.
type VerifyOwnershipRequest struct {
	IdentityNumber string `json:"identity_number" example:"10000000146"`
	SubscriberNo   string `json:"subscriber_no"   example:"TR-4412-8890"`
}

// VerifyOwnershipResponse reports the verification outcome.
type VerifyOwnershipResponse struct {
	Verified bool   `json:"verified"`
	Message  string `json:"message"`
}

// AddReadingRequest is the body for manual meter reading entry.
type AddReadingRequest struct {
	Value float64    `json:"value" example:"12.5"`
	Time  *time.Time `json:"time,omitempty"`
}

// BucketPoint is one aggregated point of a time-series chart.
type BucketPoint struct {
	Bucket time.Time `db:"bucket" json:"bucket"`
	Value  float64   `db:"value"  json:"value"`
}

// SeriesResponse is the time-bucketed consumption series for a meter, with the
// tariff so the client can show cost alongside consumption.
type SeriesResponse struct {
	MeterID   uuid.UUID     `json:"meter_id"`
	Unit      string        `json:"unit"`
	UnitPrice float64       `json:"unit_price"`
	Currency  string        `json:"currency"`
	Bucket    string        `json:"bucket"`
	From      time.Time     `json:"from"`
	To        time.Time     `json:"to"`
	Points    []BucketPoint `json:"points"`
}

// SummaryResponse is the total consumption over a period.
type SummaryResponse struct {
	MeterID uuid.UUID `json:"meter_id"`
	Unit    string    `json:"unit"`
	From    time.Time `json:"from"`
	To      time.Time `json:"to"`
	Total   float64   `json:"total"`
	Count   int       `json:"count"`
}
