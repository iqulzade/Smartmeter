package meter

import (
	"math"
	"math/rand"
	"time"

	"github.com/smartmeter/backend/internal/models"
)

// This file holds the demo data generation model. Functions are pure (given an
// explicit *rand.Rand) so they can be unit-tested deterministically. The values
// are not meant to be physically exact — only believable for a demo dashboard.

// defaultBaseline gives a per-15-minute baseline when a meter has none derived
// from historical data. electricity in kWh, water/gas in m3.
func defaultBaseline(util models.UtilityType) float64 {
	switch util {
	case models.UtilityElectricity:
		return 0.30
	case models.UtilityWater:
		return 0.02
	case models.UtilityNaturalGas:
		return 0.05
	default:
		return 0.10
	}
}

// IntervalConsumption returns the consumption for a single 15-minute interval
// ending at t, given the meter's per-interval baseline magnitude.
func IntervalConsumption(util models.UtilityType, baseline float64, t time.Time, rng *rand.Rand) float64 {
	if baseline <= 0 {
		baseline = defaultBaseline(util)
	}
	v := baseline * shapeFactor(util, t) * noiseFactor(rng)
	if v < 0 {
		v = 0
	}
	return round3(v)
}

// shapeFactor combines daily, weekly and seasonal shaping for a utility.
func shapeFactor(util models.UtilityType, t time.Time) float64 {
	switch util {
	case models.UtilityElectricity:
		return hourFactorElectricity(t.Hour()) * seasonFactorElectricity(t.Month()) * weekendFactor(t.Weekday(), 1.10)
	case models.UtilityWater:
		return hourFactorWater(t.Hour()) * weekendFactor(t.Weekday(), 1.15)
	case models.UtilityNaturalGas:
		return hourFactorGas(t.Hour()) * seasonFactorGas(t.Month()) * weekendFactor(t.Weekday(), 1.05)
	default:
		return 1
	}
}

// hourFactorElectricity: low overnight, morning and evening peaks.
func hourFactorElectricity(h int) float64 {
	switch {
	case h >= 0 && h < 6:
		return 0.45
	case h >= 6 && h < 9:
		return 1.30
	case h >= 9 && h < 17:
		return 0.95
	case h >= 17 && h < 22:
		return 1.55
	default:
		return 0.80
	}
}

// hourFactorWater: near zero overnight, sharp morning and evening spikes.
func hourFactorWater(h int) float64 {
	switch {
	case h >= 0 && h < 6:
		return 0.10
	case h >= 6 && h < 9:
		return 2.20
	case h >= 9 && h < 18:
		return 0.80
	case h >= 18 && h < 23:
		return 1.80
	default:
		return 0.30
	}
}

// hourFactorGas: cooking and hot-water spikes morning and evening.
func hourFactorGas(h int) float64 {
	switch {
	case h >= 6 && h < 9:
		return 1.60
	case h >= 18 && h < 22:
		return 1.80
	case h >= 0 && h < 6:
		return 0.70
	default:
		return 1.00
	}
}

// seasonFactorElectricity: higher in summer (cooling) and winter (heating).
func seasonFactorElectricity(m time.Month) float64 {
	switch m {
	case time.June, time.July, time.August:
		return 1.25
	case time.December, time.January, time.February:
		return 1.20
	default:
		return 1.00
	}
}

// seasonFactorGas: dominated by winter heating, minimal in summer.
func seasonFactorGas(m time.Month) float64 {
	switch m {
	case time.December, time.January, time.February:
		return 2.20
	case time.March, time.April, time.November:
		return 1.40
	case time.June, time.July, time.August:
		return 0.30
	default:
		return 0.90
	}
}

func weekendFactor(d time.Weekday, weekend float64) float64 {
	if d == time.Saturday || d == time.Sunday {
		return weekend
	}
	return 1.0
}

func noiseFactor(rng *rand.Rand) float64 {
	if rng == nil {
		return 1.0
	}
	return 1 + (rng.Float64()*2-1)*0.15 // ±15%
}

func round3(v float64) float64 {
	return math.Round(v*1000) / 1000
}
