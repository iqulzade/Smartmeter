package models

import (
	"math"
	"time"

	"github.com/google/uuid"
)

// UtilityType is the kind of utility a meter measures.
type UtilityType string

const (
	UtilityElectricity UtilityType = "electricity"
	UtilityWater       UtilityType = "water"
	UtilityNaturalGas  UtilityType = "natural_gas"
)

// Valid reports whether u is a known utility type.
func (u UtilityType) Valid() bool {
	switch u {
	case UtilityElectricity, UtilityWater, UtilityNaturalGas:
		return true
	default:
		return false
	}
}

// Unit returns the measurement unit for the utility (kWh for electricity, m3 for water/gas).
func (u UtilityType) Unit() string {
	if u == UtilityElectricity {
		return "kWh"
	}
	return "m3"
}

// Currency for all billing figures (Turkish lira).
const Currency = "₺"

// UnitPrice returns the approximate consumer tariff in TL per unit. These are
// representative demo values, not official tariffs (Faz 2: pull real tariffs).
func (u UtilityType) UnitPrice() float64 {
	switch u {
	case UtilityElectricity:
		return 2.40 // ₺/kWh
	case UtilityWater:
		return 45.0 // ₺/m³ (water + wastewater)
	case UtilityNaturalGas:
		return 6.50 // ₺/m³
	default:
		return 0
	}
}

// FixedCharge returns the monthly standing/distribution fee (sabit/dağıtım
// bedeli) added to every invoice regardless of consumption. Demo values.
func (u UtilityType) FixedCharge() float64 {
	switch u {
	case UtilityElectricity:
		return 35.0
	case UtilityWater:
		return 20.0
	case UtilityNaturalGas:
		return 30.0
	default:
		return 0
	}
}

// TaxRate returns the VAT (KDV) rate applied to the invoice subtotal. Turkey
// applies a reduced rate to water and the standard rate to energy. Demo values.
func (u UtilityType) TaxRate() float64 {
	switch u {
	case UtilityWater:
		return 0.10
	case UtilityElectricity, UtilityNaturalGas:
		return 0.20
	default:
		return 0
	}
}

// Charge is the itemised breakdown of a utility invoice. All figures are in
// Currency. Total = Subtotal + FixedCharge + TaxAmount.
type Charge struct {
	Consumption float64 `json:"consumption"`
	UnitPrice   float64 `json:"unit_price"`
	Subtotal    float64 `json:"subtotal"`
	FixedCharge float64 `json:"fixed_charge"`
	TaxRate     float64 `json:"tax_rate"`
	TaxAmount   float64 `json:"tax_amount"`
	Total       float64 `json:"total"`
}

// CalcCharge computes the invoice breakdown for a metered consumption over a
// billing period. VAT is levied on energy plus the fixed charge, matching how
// Turkish utility bills are assembled. Figures are rounded to the kuruş (2 dp).
func CalcCharge(u UtilityType, consumption float64) Charge {
	unitPrice := u.UnitPrice()
	fixed := u.FixedCharge()
	rate := u.TaxRate()
	// Round consumption first so the printed line (consumption × unit_price)
	// multiplies out exactly to the subtotal on the invoice.
	cons := round2(consumption)
	subtotal := round2(cons * unitPrice)
	tax := round2((subtotal + fixed) * rate)
	return Charge{
		Consumption: cons,
		UnitPrice:   unitPrice,
		Subtotal:    subtotal,
		FixedCharge: fixed,
		TaxRate:     rate,
		TaxAmount:   tax,
		Total:       round2(subtotal + fixed + tax),
	}
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

// Reading source values.
const (
	ReadingSourceManual    = "manual"
	ReadingSourceSimulated = "simulated"
)

// Meter is a physical metering device attached to a building and (optionally)
// owned by a user.
type Meter struct {
	ID                  uuid.UUID   `db:"id"                json:"id"`
	ExternalRef         *int64      `db:"external_ref"      json:"-"`
	BuildingID          *uuid.UUID  `db:"building_id"       json:"building_id,omitempty"`
	SiteID              *uuid.UUID  `db:"site_id"           json:"site_id,omitempty"`
	UserID              *uuid.UUID  `db:"user_id"           json:"user_id,omitempty"`
	SerialNumber        string      `db:"serial_number"     json:"serial_number"`
	UtilityType         UtilityType `db:"utility_type"      json:"utility_type"`
	InstallationDate    *time.Time  `db:"installation_date" json:"installation_date,omitempty"`
	IsSmart             bool        `db:"is_smart"          json:"is_smart"`
	Manufacturer        string      `db:"manufacturer"      json:"manufacturer,omitempty"`
	Baseline            float64     `db:"baseline"          json:"-"`
	OwnershipVerified   bool        `db:"ownership_verified"    json:"ownership_verified"`
	OwnershipVerifiedAt *time.Time  `db:"ownership_verified_at" json:"ownership_verified_at,omitempty"`
	CreatedAt           time.Time   `db:"created_at"        json:"created_at"`
}

// Reading is a single time-series consumption sample.
type Reading struct {
	Time    time.Time  `db:"time"     json:"time"`
	MeterID uuid.UUID  `db:"meter_id" json:"meter_id"`
	UserID  *uuid.UUID `db:"user_id"  json:"-"`
	Value   float64    `db:"value"    json:"value"`
	Unit    string     `db:"unit"     json:"unit"`
	Source  string     `db:"source"   json:"source"`
}
