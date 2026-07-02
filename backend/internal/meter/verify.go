package meter

import (
	"context"
	"fmt"
	"strings"

	"github.com/smartmeter/backend/internal/models"
	"github.com/smartmeter/backend/internal/platform/edevlet"
)

// VerifyInput is the ownership claim to check. SerialNumber/UtilityType are
// filled from the meter; identity and subscriber number come from the user.
type VerifyInput struct {
	IdentityNumber string
	SubscriberNo   string
	SerialNumber   string
	UtilityType    models.UtilityType
}

// VerifyResult is the verifier's decision. Reason is a user-facing message when
// verification is refused.
type VerifyResult struct {
	Verified bool
	Reason   string
}

// OwnershipVerifier abstracts the ownership authority (E-Devlet) so the flow is
// testable and works offline via a mock in local dev.
type OwnershipVerifier interface {
	Verify(ctx context.Context, in VerifyInput) (VerifyResult, error)
	Name() string
}

// MockVerifier approves any well-formed claim. Local/dev only — selected when no
// E-Devlet credentials are configured.
type MockVerifier struct{}

// NewMockVerifier returns a no-credentials ownership verifier.
func NewMockVerifier() OwnershipVerifier { return MockVerifier{} }

func (MockVerifier) Name() string { return "mock" }

func (MockVerifier) Verify(_ context.Context, in VerifyInput) (VerifyResult, error) {
	if !ValidTCKN(in.IdentityNumber) {
		return VerifyResult{Verified: false, Reason: "T.C. kimlik numarası geçersiz"}, nil
	}
	if strings.TrimSpace(in.SubscriberNo) == "" {
		return VerifyResult{Verified: false, Reason: "Abone/tesisat numarası gerekli"}, nil
	}
	return VerifyResult{Verified: true}, nil
}

// edevletVerifier adapts the E-Devlet client to OwnershipVerifier.
type edevletVerifier struct {
	client *edevlet.Client
}

// NewEdevletVerifier wraps an E-Devlet client as an OwnershipVerifier.
func NewEdevletVerifier(client *edevlet.Client) OwnershipVerifier {
	return edevletVerifier{client: client}
}

func (edevletVerifier) Name() string { return "edevlet" }

func (v edevletVerifier) Verify(ctx context.Context, in VerifyInput) (VerifyResult, error) {
	if !ValidTCKN(in.IdentityNumber) {
		return VerifyResult{Verified: false, Reason: "T.C. kimlik numarası geçersiz"}, nil
	}
	resp, err := v.client.VerifyOwnership(ctx, edevlet.VerifyRequest{
		IdentityNumber: in.IdentityNumber,
		SubscriberNo:   in.SubscriberNo,
		SerialNumber:   in.SerialNumber,
		UtilityType:    string(in.UtilityType),
	})
	if err != nil {
		return VerifyResult{}, fmt.Errorf("meter: edevlet verify: %w", err)
	}
	return VerifyResult{Verified: resp.Verified, Reason: resp.Reason}, nil
}

// ValidTCKN reports whether s is a structurally valid Turkish national ID: 11
// digits, non-zero leading digit, and the two official checksum digits.
func ValidTCKN(s string) bool {
	s = strings.TrimSpace(s)
	if len(s) != 11 || s[0] == '0' {
		return false
	}
	var d [11]int
	for i := 0; i < 11; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
		d[i] = int(s[i] - '0')
	}
	oddSum := d[0] + d[2] + d[4] + d[6] + d[8]
	evenSum := d[1] + d[3] + d[5] + d[7]
	if (oddSum*7-evenSum)%10 != d[9] {
		return false
	}
	total := 0
	for i := 0; i < 10; i++ {
		total += d[i]
	}
	return total%10 == d[10]
}
