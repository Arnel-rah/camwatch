package report

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type Client struct {
	endpoint string
	token    string
	http     *http.Client
}

func NewClient(endpoint, token string) (*Client, error) {
	return NewClientWithCA(endpoint, token, "")
}

func NewClientWithCA(endpoint, token, caPath string) (*Client, error) {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, fmt.Errorf("invalid report endpoint: %w", err)
	}
	if parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil || parsed.Fragment != "" ||
		(parsed.Path != "" && parsed.Path != "/") || parsed.RawQuery != "" || parsed.ForceQuery {
		return nil, fmt.Errorf("report endpoint must be an HTTPS origin without user info, path, query, or fragment")
	}
	if len(token) < 32 {
		return nil, fmt.Errorf("report token must contain at least 32 characters")
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if caPath != "" {
		caPEM, err := os.ReadFile(caPath)
		if err != nil {
			return nil, fmt.Errorf("read report CA certificate: %w", err)
		}
		roots, err := x509.SystemCertPool()
		if err != nil || roots == nil {
			roots = x509.NewCertPool()
		}
		if !roots.AppendCertsFromPEM(caPEM) {
			return nil, fmt.Errorf("report CA file contains no valid certificates")
		}
		tlsConfig.RootCAs = roots
	}
	return &Client{
		endpoint: strings.TrimRight(endpoint, "/"),
		token:    token,
		http: &http.Client{
			Timeout: 10 * time.Second,
			Transport: &http.Transport{
				TLSClientConfig: tlsConfig,
			},
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

func (c *Client) Send(ctx context.Context, batch Batch) error {
	if err := Validate(batch); err != nil {
		return fmt.Errorf("validate report: %w", err)
	}
	payload, err := json.Marshal(batch)
	if err != nil {
		return fmt.Errorf("encode report: %w", err)
	}
	if len(payload) > MaxReportBytes {
		return fmt.Errorf("report exceeds maximum size of %d bytes", MaxReportBytes)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint+"/api/v1/reports", bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("create report request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+c.token)

	response, err := c.http.Do(request)
	if err != nil {
		return fmt.Errorf("send report: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusAccepted {
		message, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return fmt.Errorf("report endpoint returned %s: %s", response.Status, strings.TrimSpace(string(message)))
	}
	return nil
}
