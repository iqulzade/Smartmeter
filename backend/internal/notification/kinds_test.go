package notification

import (
	"testing"

	"github.com/smartmeter/backend/internal/models"
	"github.com/stretchr/testify/assert"
)

func TestPaymentResultContent(t *testing.T) {
	ok := paymentResultContent("SM-1", true)
	assert.Equal(t, models.NotificationPaymentSuccess, ok.Type)
	assert.Contains(t, ok.Body, "SM-1")
	assert.Contains(t, ok.Body, "başarıyla")

	fail := paymentResultContent("SM-2", false)
	assert.Equal(t, models.NotificationPaymentFailed, fail.Type)
	assert.Contains(t, fail.Body, "SM-2")
	assert.Contains(t, fail.Body, "tamamlanamadı")
}

func TestOwnershipVerifiedContent(t *testing.T) {
	c := ownershipVerifiedContent("ELE-9")
	assert.Equal(t, models.NotificationOwnershipVerified, c.Type)
	assert.Contains(t, c.Body, "ELE-9")
	assert.Contains(t, c.Title, "doğrulandı")
}

func TestPremiumActivatedContent(t *testing.T) {
	c := premiumActivatedContent()
	assert.Equal(t, models.NotificationPremiumActivated, c.Type)
	assert.Contains(t, c.Title, "Premium")
}
