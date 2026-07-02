package models

import (
	"time"

	"github.com/google/uuid"
)

// Role is the platform-level authorization axis (RBAC). Most users are plain
// "user"; only platform operators get "admin". Feature access and data scope
// are NOT decided here — see AccountType and the subscription package.
type Role string

const (
	RoleUser  Role = "user"
	RoleAdmin Role = "admin"
)

// Valid reports whether r is a known role.
func (r Role) Valid() bool {
	return r == RoleUser || r == RoleAdmin
}

// AccountType is the data-scope axis: it determines which entities a user can
// reach (their own meters, a whole site, an organisation's meters, etc.).
type AccountType string

const (
	AccountIndividual AccountType = "individual"
	AccountSite       AccountType = "site"
	AccountBusiness   AccountType = "business"
	AccountEnterprise AccountType = "enterprise"
)

// Valid reports whether a is a known account type.
func (a AccountType) Valid() bool {
	switch a {
	case AccountIndividual, AccountSite, AccountBusiness, AccountEnterprise:
		return true
	default:
		return false
	}
}

type User struct {
	ID                  uuid.UUID   `db:"id"                   json:"id"`
	Email               string      `db:"email"                json:"email"`
	PasswordHash        string      `db:"password_hash"        json:"-"`
	FullName            string      `db:"full_name"            json:"full_name"`
	Phone               string      `db:"phone"                json:"phone,omitempty"`
	Role                Role        `db:"role"                 json:"role"`
	AccountType         AccountType `db:"account_type"         json:"account_type"`
	TOTPSecret          string      `db:"totp_secret"          json:"-"`
	TOTPEnabled         bool        `db:"totp_enabled"         json:"totp_enabled"`
	IsActive            bool        `db:"is_active"            json:"is_active"`
	SiteID              *uuid.UUID  `db:"site_id"              json:"site_id,omitempty"`
	DeletionRequestedAt *time.Time  `db:"deletion_requested_at" json:"deletion_requested_at,omitempty"`
	CreatedAt           time.Time   `db:"created_at"           json:"created_at"`
	UpdatedAt           time.Time   `db:"updated_at"           json:"updated_at"`
}

type Site struct {
	ID        uuid.UUID `db:"id"         json:"id"`
	Name      string    `db:"name"       json:"name"`
	Address   string    `db:"address"    json:"address"`
	City      string    `db:"city"       json:"city"`
	District  string    `db:"district"   json:"district"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
}

type AuditLog struct {
	ID        uuid.UUID `db:"id"         json:"id"`
	UserID    uuid.UUID `db:"user_id"    json:"user_id"`
	Action    string    `db:"action"     json:"action"`
	Resource  string    `db:"resource"   json:"resource"`
	Detail    string    `db:"detail"     json:"detail"`
	IP        string    `db:"ip"         json:"ip"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
}
