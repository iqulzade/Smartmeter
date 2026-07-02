package meter

import (
	"math/rand"
	"testing"
	"time"

	"github.com/smartmeter/backend/internal/models"
	"github.com/stretchr/testify/assert"
)

func TestIntervalConsumption_PositiveAndScales(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	ts := time.Date(2026, 6, 1, 19, 0, 0, 0, time.UTC) // evening peak

	low := IntervalConsumption(models.UtilityElectricity, 0.2, ts, rng)
	high := IntervalConsumption(models.UtilityElectricity, 2.0, ts, rng)

	assert.Greater(t, low, 0.0)
	assert.Greater(t, high, low, "higher baseline must yield higher consumption")
}

func TestIntervalConsumption_UsesDefaultWhenNoBaseline(t *testing.T) {
	rng := rand.New(rand.NewSource(2))
	v := IntervalConsumption(models.UtilityWater, 0, time.Now(), rng)
	assert.Greater(t, v, 0.0)
}

func TestIntervalConsumption_NilRngDeterministic(t *testing.T) {
	ts := time.Date(2026, 1, 15, 8, 0, 0, 0, time.UTC)
	// nil rng => noise factor 1.0 => deterministic
	a := IntervalConsumption(models.UtilityNaturalGas, 1.0, ts, nil)
	b := IntervalConsumption(models.UtilityNaturalGas, 1.0, ts, nil)
	assert.Equal(t, a, b)
}

func TestHourFactors_NightLowerThanEvening(t *testing.T) {
	assert.Less(t, hourFactorElectricity(3), hourFactorElectricity(20))
	assert.Less(t, hourFactorWater(3), hourFactorWater(8))
}

func TestSeasonFactors(t *testing.T) {
	// Gas: winter much higher than summer.
	assert.Greater(t, seasonFactorGas(time.January), seasonFactorGas(time.July))
	// Electricity: summer higher than a mild spring month.
	assert.Greater(t, seasonFactorElectricity(time.July), seasonFactorElectricity(time.April))
}

func TestWeekendFactor(t *testing.T) {
	assert.Equal(t, 1.2, weekendFactor(time.Sunday, 1.2))
	assert.Equal(t, 1.0, weekendFactor(time.Monday, 1.2))
}

func TestShapeFactor_AllHoursAndMonths(t *testing.T) {
	utils := []models.UtilityType{models.UtilityElectricity, models.UtilityWater, models.UtilityNaturalGas, models.UtilityType("x")}
	for _, u := range utils {
		for month := 1; month <= 12; month++ {
			for hour := 0; hour < 24; hour++ {
				ts := time.Date(2026, time.Month(month), 10, hour, 0, 0, 0, time.UTC)
				if shapeFactor(u, ts) < 0 {
					t.Fatalf("negative shape for %s m=%d h=%d", u, month, hour)
				}
			}
		}
	}
}

func TestDefaultBaseline(t *testing.T) {
	assert.Greater(t, defaultBaseline(models.UtilityElectricity), defaultBaseline(models.UtilityWater))
	assert.Greater(t, defaultBaseline(models.UtilityType("x")), 0.0)
}
