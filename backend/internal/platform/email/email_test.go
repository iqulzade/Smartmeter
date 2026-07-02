package email

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestLogSender_Send(t *testing.T) {
	s := NewLogSender(testLogger())
	assert.Equal(t, "log", s.Name())
	err := s.Send(context.Background(), Message{To: "a@b.com", Subject: "Hi", Body: "Body"})
	require.NoError(t, err)
}

func TestBuildMIME(t *testing.T) {
	out := string(buildMIME("SmartMeter <no-reply@sm.local>", Message{
		To:      "user@example.com",
		Subject: "Faturanız ödendi",
		Body:    "Merhaba,\nÖdemeniz alındı.",
	}))
	assert.Contains(t, out, "From: SmartMeter <no-reply@sm.local>\r\n")
	assert.Contains(t, out, "To: user@example.com\r\n")
	assert.Contains(t, out, "Subject: Faturanız ödendi\r\n")
	assert.Contains(t, out, "charset=\"UTF-8\"")
	// Header/body separated by a blank line.
	assert.True(t, strings.Contains(out, "\r\n\r\nMerhaba,\nÖdemeniz alındı."))
}

func TestSenderAddress(t *testing.T) {
	cases := map[string]string{
		"SmartMeter <no-reply@sm.local>": "no-reply@sm.local",
		"plain@sm.local":                 "plain@sm.local",
		"<only@sm.local>":                "only@sm.local",
	}
	for in, want := range cases {
		assert.Equal(t, want, senderAddress(in), in)
	}
}

func TestNewSMTPSender(t *testing.T) {
	s := NewSMTPSender("smtp.example.com", 587, "user", "pass", "from@example.com")
	assert.Equal(t, "smtp", s.Name())
	assert.Equal(t, "smtp.example.com:587", s.addr)
	assert.NotNil(t, s.auth)

	// No username → no auth object.
	noAuth := NewSMTPSender("smtp.example.com", 25, "", "", "from@example.com")
	assert.Nil(t, noAuth.auth)
}
