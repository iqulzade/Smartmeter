package models

import (
	"time"

	"github.com/google/uuid"
)

// NotificationType is the machine-readable kind of a notification. The frontend
// may map it to an icon; the stored title/body are already localised (Turkish).
type NotificationType string

const (
	NotificationPaymentSuccess    NotificationType = "payment_success"
	NotificationPaymentFailed     NotificationType = "payment_failed"
	NotificationOwnershipVerified NotificationType = "ownership_verified"
	NotificationInvoiceIssued     NotificationType = "invoice_issued"
	NotificationPremiumActivated  NotificationType = "premium_activated"
)

// Notification is one in-app message shown in the user's notification centre.
type Notification struct {
	ID        uuid.UUID        `db:"id"         json:"id"`
	UserID    uuid.UUID        `db:"user_id"    json:"-"`
	Type      NotificationType `db:"type"       json:"type"`
	Title     string           `db:"title"      json:"title"`
	Body      string           `db:"body"       json:"body"`
	IsRead    bool             `db:"is_read"    json:"is_read"`
	ReadAt    *time.Time       `db:"read_at"    json:"read_at,omitempty"`
	CreatedAt time.Time        `db:"created_at" json:"created_at"`
}

// Push device platforms.
const (
	PushPlatformWeb     = "web"
	PushPlatformAndroid = "android"
	PushPlatformIOS     = "ios"
)

// PushDevice is a registered FCM token used as a push-notification target.
type PushDevice struct {
	ID         uuid.UUID `db:"id"           json:"id"`
	UserID     uuid.UUID `db:"user_id"      json:"-"`
	Token      string    `db:"token"        json:"-"`
	Platform   string    `db:"platform"     json:"platform"`
	CreatedAt  time.Time `db:"created_at"   json:"created_at"`
	LastSeenAt time.Time `db:"last_seen_at" json:"last_seen_at"`
}

// ValidPushPlatform reports whether p is a known push platform.
func ValidPushPlatform(p string) bool {
	switch p {
	case PushPlatformWeb, PushPlatformAndroid, PushPlatformIOS:
		return true
	default:
		return false
	}
}
