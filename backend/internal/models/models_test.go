package models

import "testing"

func TestRoleValid(t *testing.T) {
	if !RoleUser.Valid() || !RoleAdmin.Valid() {
		t.Error("expected user and admin to be valid roles")
	}
	if Role("superuser").Valid() {
		t.Error("expected unknown role to be invalid")
	}
}

func TestAccountTypeValid(t *testing.T) {
	for _, a := range []AccountType{AccountIndividual, AccountSite, AccountBusiness, AccountEnterprise} {
		if !a.Valid() {
			t.Errorf("expected %q to be valid", a)
		}
	}
	if AccountType("villa").Valid() {
		t.Error("expected unknown account type to be invalid")
	}
}

func TestPlanValid(t *testing.T) {
	for _, p := range []Plan{PlanFree, PlanPremium, PlanSite, PlanBusiness, PlanEnterprise} {
		if !p.Valid() {
			t.Errorf("expected %q to be valid", p)
		}
	}
	if Plan("platinum").Valid() {
		t.Error("expected unknown plan to be invalid")
	}
}

func TestPlanHasFeature(t *testing.T) {
	tests := []struct {
		plan    Plan
		feature Feature
		want    bool
	}{
		{PlanFree, FeatureLSTMForecast, false},
		{PlanFree, FeaturePDFReport, false},
		{PlanPremium, FeatureLSTMForecast, true},
		{PlanPremium, FeatureMultiMeter, false},
		{PlanBusiness, FeatureMultiMeter, true},
		{PlanEnterprise, FeatureRenewableModule, true},
		{Plan("unknown"), FeatureLSTMForecast, false},
	}
	for _, tt := range tests {
		if got := PlanHasFeature(tt.plan, tt.feature); got != tt.want {
			t.Errorf("PlanHasFeature(%q,%q)=%v want %v", tt.plan, tt.feature, got, tt.want)
		}
	}
}

func TestUtilityType(t *testing.T) {
	if UtilityElectricity.Unit() != "kWh" {
		t.Errorf("electricity unit should be kWh, got %s", UtilityElectricity.Unit())
	}
	if UtilityWater.Unit() != "m3" || UtilityNaturalGas.Unit() != "m3" {
		t.Error("water and gas unit should be m3")
	}
	for _, u := range []UtilityType{UtilityElectricity, UtilityWater, UtilityNaturalGas} {
		if !u.Valid() {
			t.Errorf("expected %q valid", u)
		}
	}
	if UtilityType("steam").Valid() {
		t.Error("unknown utility should be invalid")
	}
}

func TestCalcCharge(t *testing.T) {
	// Electricity: 100 kWh × 2.40 = 240 subtotal; +35 fixed; KDV 20% of 275 = 55; total 330.
	c := CalcCharge(UtilityElectricity, 100)
	if c.Subtotal != 240 {
		t.Errorf("subtotal=%v want 240", c.Subtotal)
	}
	if c.FixedCharge != 35 {
		t.Errorf("fixed=%v want 35", c.FixedCharge)
	}
	if c.TaxRate != 0.20 {
		t.Errorf("taxRate=%v want 0.20", c.TaxRate)
	}
	if c.TaxAmount != 55 {
		t.Errorf("tax=%v want 55", c.TaxAmount)
	}
	if c.Total != 330 {
		t.Errorf("total=%v want 330", c.Total)
	}
	if c.Total <= c.Subtotal {
		t.Error("total must exceed subtotal (fixed + tax)")
	}
}

func TestCalcCharge_WaterReducedVAT(t *testing.T) {
	// Water uses the reduced 10% rate.
	c := CalcCharge(UtilityWater, 10) // 10 m³ × 45 = 450; +20 fixed; 10% of 470 = 47; total 517.
	if c.TaxRate != 0.10 {
		t.Errorf("water taxRate=%v want 0.10", c.TaxRate)
	}
	if c.TaxAmount != 47 {
		t.Errorf("water tax=%v want 47", c.TaxAmount)
	}
	if c.Total != 517 {
		t.Errorf("water total=%v want 517", c.Total)
	}
}

func TestCalcCharge_Rounding(t *testing.T) {
	// Figures must round to 2 decimals (kuruş).
	c := CalcCharge(UtilityNaturalGas, 33.333)
	if got := round2(c.Subtotal); got != c.Subtotal {
		t.Errorf("subtotal not rounded to 2dp: %v", c.Subtotal)
	}
	if got := round2(c.Total); got != c.Total {
		t.Errorf("total not rounded to 2dp: %v", got)
	}
}

func TestCalcCharge_Unknown(t *testing.T) {
	c := CalcCharge(UtilityType("steam"), 100)
	if c.Total != 0 {
		t.Errorf("unknown utility total=%v want 0", c.Total)
	}
}

func TestFeaturesForPlan(t *testing.T) {
	if got := FeaturesForPlan(PlanFree); len(got) != 0 {
		t.Errorf("expected free plan to have no features, got %v", got)
	}
	if got := FeaturesForPlan(PlanPremium); len(got) != 4 {
		t.Errorf("expected premium to have 4 features, got %d", len(got))
	}
}
