package notification

import "github.com/smartmeter/backend/internal/models"

// ListResponse is the notification centre payload: the items plus the unread
// count for the badge.
type ListResponse struct {
	Notifications []models.Notification `json:"notifications"`
	Unread        int                   `json:"unread"`
}

// UnreadResponse carries just the unread count (badge polling).
type UnreadResponse struct {
	Unread int `json:"unread"`
}

// RegisterDeviceRequest registers a push token as a delivery target.
type RegisterDeviceRequest struct {
	Token    string `json:"token"`
	Platform string `json:"platform"`
}
