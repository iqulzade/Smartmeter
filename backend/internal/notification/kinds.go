package notification

import (
	"fmt"

	"github.com/smartmeter/backend/internal/models"
)

// content is the localised (Turkish) title/body for a notification kind. The
// builders below are pure so they can be unit-tested without any I/O.
type content struct {
	Type  models.NotificationType
	Title string
	Body  string
}

// paymentResultContent builds the message for a payment outcome.
func paymentResultContent(invoiceNumber string, success bool) content {
	if success {
		return content{
			Type:  models.NotificationPaymentSuccess,
			Title: "Faturanız ödendi",
			Body:  fmt.Sprintf("%s numaralı faturanızın ödemesi başarıyla alındı.", invoiceNumber),
		}
	}
	return content{
		Type:  models.NotificationPaymentFailed,
		Title: "Ödeme tamamlanamadı",
		Body:  fmt.Sprintf("%s numaralı faturanızın ödemesi tamamlanamadı. Lütfen tekrar deneyin.", invoiceNumber),
	}
}

// ownershipVerifiedContent builds the message for a successful E-Devlet
// ownership verification.
func ownershipVerifiedContent(serial string) content {
	return content{
		Type:  models.NotificationOwnershipVerified,
		Title: "Sayaç sahipliği doğrulandı",
		Body:  fmt.Sprintf("%s numaralı sayacınızın sahipliği E-Devlet üzerinden doğrulandı.", serial),
	}
}

// premiumActivatedContent builds the message for a successful Premium purchase.
func premiumActivatedContent() content {
	return content{
		Type:  models.NotificationPremiumActivated,
		Title: "Premium aktifleştirildi",
		Body:  "Premium aboneliğiniz etkinleştirildi. LSTM tahmini, anomali tespiti ve PDF rapor özellikleri artık kullanımınıza açık.",
	}
}
