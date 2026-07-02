package meter

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/smartmeter/backend/internal/models"
	"github.com/smartmeter/backend/internal/platform/edevlet"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidTCKN(t *testing.T) {
	assert.True(t, ValidTCKN("10000000146"))  // valid checksum
	assert.False(t, ValidTCKN("12345678901")) // bad checksum
	assert.False(t, ValidTCKN("01000000146")) // leading zero
	assert.False(t, ValidTCKN("1234567890"))  // too short
	assert.False(t, ValidTCKN("1000000014a")) // non-digit
	assert.False(t, ValidTCKN(""))
}

func TestMockVerifier(t *testing.T) {
	v := NewMockVerifier()
	assert.Equal(t, "mock", v.Name())

	ok, _ := v.Verify(context.Background(), VerifyInput{IdentityNumber: "10000000146", SubscriberNo: "TR-1"})
	assert.True(t, ok.Verified)

	bad, _ := v.Verify(context.Background(), VerifyInput{IdentityNumber: "111", SubscriberNo: "TR-1"})
	assert.False(t, bad.Verified)

	noSub, _ := v.Verify(context.Background(), VerifyInput{IdentityNumber: "10000000146", SubscriberNo: "  "})
	assert.False(t, noSub.Verified)
}

func TestEdevletVerifier(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") == "" {
			t.Error("missing api key header")
		}
		var req edevlet.VerifyRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		_ = json.NewEncoder(w).Encode(edevlet.VerifyResponse{Verified: req.SubscriberNo == "match", Reason: "n/a"})
	}))
	defer srv.Close()

	v := NewEdevletVerifier(edevlet.New(srv.URL, "key"))
	assert.Equal(t, "edevlet", v.Name())

	ok, err := v.Verify(context.Background(), VerifyInput{IdentityNumber: "10000000146", SubscriberNo: "match", UtilityType: models.UtilityElectricity})
	require.NoError(t, err)
	assert.True(t, ok.Verified)

	no, err := v.Verify(context.Background(), VerifyInput{IdentityNumber: "10000000146", SubscriberNo: "nope"})
	require.NoError(t, err)
	assert.False(t, no.Verified)

	// Invalid identity short-circuits before the network call.
	bad, err := v.Verify(context.Background(), VerifyInput{IdentityNumber: "111", SubscriberNo: "match"})
	require.NoError(t, err)
	assert.False(t, bad.Verified)
}
