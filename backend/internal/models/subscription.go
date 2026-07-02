package models

import (
	"time"

	"github.com/google/uuid"
)

// Plan is the billing/feature axis. It gates which premium features a user may
// use; it is independent from Role (RBAC) and AccountType (data scope).
type Plan string

const (
	PlanFree       Plan = "free"
	PlanPremium    Plan = "premium"
	PlanSite       Plan = "site"
	PlanBusiness   Plan = "business"
	PlanEnterprise Plan = "enterprise"
)

// Valid reports whether p is a known plan.
func (p Plan) Valid() bool {
	switch p {
	case PlanFree, PlanPremium, PlanSite, PlanBusiness, PlanEnterprise:
		return true
	default:
		return false
	}
}

// SubscriptionStatus mirrors the lifecycle reported by the payment provider.
type SubscriptionStatus string

const (
	SubStatusTrialing SubscriptionStatus = "trialing"
	SubStatusActive   SubscriptionStatus = "active"
	SubStatusPastDue  SubscriptionStatus = "past_due"
	SubStatusCanceled SubscriptionStatus = "canceled"
)

// Feature is an entitlement that a plan may grant.
type Feature string

const (
	FeatureLSTMForecast     Feature = "lstm_forecast"
	FeatureAnomalyDetection Feature = "anomaly_detection"
	FeaturePDFReport        Feature = "pdf_report"
	FeatureRenewableModule  Feature = "renewable_module"
	FeatureMultiMeter       Feature = "multi_meter"
)

// planFeatures is the single source of truth mapping a plan to the features it
// grants. Resolving entitlements from this catalogue keeps feature checks out
// of the database (no query per request). Higher tiers inherit premium features.
var planFeatures = map[Plan]map[Feature]bool{
	PlanFree: {},
	PlanPremium: {
		FeatureLSTMForecast:     true,
		FeatureAnomalyDetection: true,
		FeaturePDFReport:        true,
		FeatureRenewableModule:  true,
	},
	PlanSite: {
		FeatureLSTMForecast:     true,
		FeatureAnomalyDetection: true,
		FeaturePDFReport:        true,
		FeatureMultiMeter:       true,
	},
	PlanBusiness: {
		FeatureLSTMForecast:     true,
		FeatureAnomalyDetection: true,
		FeaturePDFReport:        true,
		FeatureMultiMeter:       true,
	},
	PlanEnterprise: {
		FeatureLSTMForecast:     true,
		FeatureAnomalyDetection: true,
		FeaturePDFReport:        true,
		FeatureRenewableModule:  true,
		FeatureMultiMeter:       true,
	},
}

// PlanHasFeature reports whether the given plan grants the given feature.
func PlanHasFeature(plan Plan, feature Feature) bool {
	return planFeatures[plan][feature]
}

// FeaturesForPlan returns the sorted-free list of features a plan grants.
func FeaturesForPlan(plan Plan) []Feature {
	features := make([]Feature, 0, len(planFeatures[plan]))
	for f, ok := range planFeatures[plan] {
		if ok {
			features = append(features, f)
		}
	}
	return features
}

// Subscription is the persisted billing record for a user. Entitlements are
// derived from Plan via the catalogue above rather than stored per row.
type Subscription struct {
	ID                    uuid.UUID          `db:"id"                      json:"id"`
	UserID                uuid.UUID          `db:"user_id"                 json:"user_id"`
	Plan                  Plan               `db:"plan"                    json:"plan"`
	Status                SubscriptionStatus `db:"status"                  json:"status"`
	CurrentPeriodStart    time.Time          `db:"current_period_start"    json:"current_period_start"`
	CurrentPeriodEnd      time.Time          `db:"current_period_end"      json:"current_period_end"`
	IyzicoSubscriptionRef string             `db:"iyzico_subscription_ref" json:"-"`
	IyzicoCustomerRef     string             `db:"iyzico_customer_ref"     json:"-"`
	CreatedAt             time.Time          `db:"created_at"              json:"created_at"`
	UpdatedAt             time.Time          `db:"updated_at"              json:"updated_at"`
}
