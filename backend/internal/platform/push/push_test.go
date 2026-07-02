package push

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestLogSender_Send(t *testing.T) {
	s := NewLogSender(testLogger())
	assert.Equal(t, "log", s.Name())
	err := s.Send(context.Background(), Message{Tokens: []string{"t1"}, Title: "Hi", Body: "Body"})
	require.NoError(t, err)
}

func TestFCMSender_Send(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		assert.Equal(t, "key=secret", r.Header.Get("Authorization"))
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":1}`))
	}))
	defer srv.Close()

	s := NewFCMSender("secret")
	s.endpoint = srv.URL

	err := s.Send(context.Background(), Message{Tokens: []string{"a", "b"}, Title: "T", Body: "B"})
	require.NoError(t, err)
	assert.Equal(t, 2, calls) // one request per token
	assert.Equal(t, "fcm", s.Name())
}

func TestFCMSender_EmptyTokens(t *testing.T) {
	s := NewFCMSender("secret")
	s.endpoint = "http://127.0.0.1:0" // must not be hit
	require.NoError(t, s.Send(context.Background(), Message{Title: "T", Body: "B"}))
}

func TestFCMSender_ErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("bad key"))
	}))
	defer srv.Close()

	s := NewFCMSender("secret")
	s.endpoint = srv.URL
	err := s.Send(context.Background(), Message{Tokens: []string{"a"}, Title: "T", Body: "B"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "401")
}
