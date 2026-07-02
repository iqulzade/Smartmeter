package user

import "github.com/smartmeter/backend/internal/models"

// UpdateProfileRequest is the body for PATCH /me.
type UpdateProfileRequest struct {
	FullName string `json:"full_name" example:"Ahmet Yılmaz"`
	Phone    string `json:"phone" example:"5551112233"`
}

// UpdateRoleRequest is the admin body for changing a user's RBAC role.
type UpdateRoleRequest struct {
	Role models.Role `json:"role" example:"admin"`
}

// UpdateStatusRequest is the admin body for activating/deactivating a user.
type UpdateStatusRequest struct {
	IsActive bool `json:"is_active"`
}

// SubscriptionResponse describes the user's plan and the features it unlocks.
type SubscriptionResponse struct {
	Subscription *models.Subscription `json:"subscription"`
	Features     []models.Feature     `json:"features"`
}

// UserListResponse is the paginated admin listing.
type UserListResponse struct {
	Users  []models.User `json:"users"`
	Total  int           `json:"total"`
	Limit  int           `json:"limit"`
	Offset int           `json:"offset"`
}
