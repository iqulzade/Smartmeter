// Package edevlet is a thin client for E-Devlet (e-Devlet Kapısı) meter-ownership
// verification. Real access is not openly available in Faz 1; this issues a
// best-effort authenticated request and parses a {verified,reason} response, so
// wiring a real endpoint later needs no call-site changes.
package edevlet

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type Client struct {
	baseURL string
	apiKey  string
	http    *http.Client
}

func New(baseURL, apiKey string) *Client {
	return &Client{baseURL: baseURL, apiKey: apiKey, http: &http.Client{Timeout: 15 * time.Second}}
}

// VerifyRequest is the ownership check payload.
type VerifyRequest struct {
	IdentityNumber string `json:"identityNumber"`
	SubscriberNo   string `json:"subscriberNo"`
	SerialNumber   string `json:"serialNumber"`
	UtilityType    string `json:"utilityType"`
}

// VerifyResponse is the provider's decision.
type VerifyResponse struct {
	Verified bool   `json:"verified"`
	Reason   string `json:"reason"`
}

// VerifyOwnership posts the request to the configured endpoint.
func (c *Client) VerifyOwnership(ctx context.Context, req VerifyRequest) (*VerifyResponse, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("edevlet: marshal: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/verify", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("edevlet: build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-API-Key", c.apiKey)

	resp, err := c.http.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("edevlet: request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("edevlet: read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("edevlet: unexpected status %d: %s", resp.StatusCode, string(respBody))
	}
	var out VerifyResponse
	if err := json.Unmarshal(respBody, &out); err != nil {
		return nil, fmt.Errorf("edevlet: decode response: %w", err)
	}
	return &out, nil
}
