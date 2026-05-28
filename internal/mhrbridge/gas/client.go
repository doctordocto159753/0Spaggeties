package gas

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"falafel/internal/transport"
)

type Client struct {
	httpClient *http.Client
	pool       *ScriptPool
	gasHost    string
	googleIP   string
	frontSNI   string
	verifySSL  bool
	authKey    string
	timeout    time.Duration
}

type bootstrapResponse struct {
	Ticket string `json:"ticket"`
}

type LegacyRequest struct {
	Method     string            `json:"method"`
	URL        string            `json:"url"`
	Headers    map[string]string `json:"headers,omitempty"`
	BodyBase64 string            `json:"body_base64,omitempty"`
	TimeoutMS  int               `json:"timeout_ms,omitempty"`
}

type LegacyResponse struct {
	Status     int               `json:"status"`
	Headers    map[string]string `json:"headers"`
	BodyBase64 string            `json:"body_base64"`
	Truncated  bool              `json:"truncated"`
}

type RawTCPBootstrapResponse struct {
	Ticket    string `json:"ticket"`
	Carrier   string `json:"carrier"`
	ExpiresIn int    `json:"expires_in"`
	Note      string `json:"note"`
}

func NewClient(httpClient *http.Client, pool *ScriptPool, gasHost, googleIP, frontSNI, authKey string, verifySSL bool, timeout time.Duration) (*Client, error) {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: timeout}
	}
	if pool == nil {
		return nil, fmt.Errorf("gas client requires script pool")
	}
	if strings.TrimSpace(authKey) == "" {
		return nil, fmt.Errorf("gas client requires auth key")
	}
	normalizedHost := strings.TrimSpace(gasHost)
	if normalizedHost == "" {
		normalizedHost = "script.google.com"
	}
	transport := buildFrontedTransport(httpClient.Transport, normalizedHost, strings.TrimSpace(googleIP), strings.TrimSpace(frontSNI), verifySSL, timeout)
	httpClient.Transport = transport
	return &Client{
		httpClient: httpClient,
		pool:       pool,
		gasHost:    normalizedHost,
		googleIP:   strings.TrimSpace(googleIP),
		frontSNI:   strings.TrimSpace(frontSNI),
		verifySSL:  verifySSL,
		authKey:    authKey,
		timeout:    timeout,
	}, nil
}

func (c *Client) BootstrapTicket(ctx context.Context, target transport.Target) (string, error) {
	var parsed bootstrapResponse
	if err := c.postMode(ctx, "bootstrap_worker", map[string]any{
		"target_host": target.Host,
		"target_port": target.Port,
	}, &parsed); err != nil {
		return "", err
	}
	if strings.TrimSpace(parsed.Ticket) == "" {
		return "", ErrNoTicket
	}
	return parsed.Ticket, nil
}

func (c *Client) LegacyGASJSON(ctx context.Context, legacy LegacyRequest) (LegacyResponse, error) {
	var parsed LegacyResponse
	err := c.postMode(ctx, "legacy_gas_json", map[string]any{"request": legacy}, &parsed)
	return parsed, err
}

func (c *Client) RawTCPBootstrap(ctx context.Context, target transport.Target, preferredCarrier string) (RawTCPBootstrapResponse, error) {
	var parsed RawTCPBootstrapResponse
	if err := c.postMode(ctx, "raw_tcp_bootstrap", map[string]any{
		"target_host":       target.Host,
		"target_port":       target.Port,
		"preferred_carrier": preferredCarrier,
	}, &parsed); err != nil {
		return RawTCPBootstrapResponse{}, err
	}
	if strings.TrimSpace(parsed.Ticket) == "" {
		return RawTCPBootstrapResponse{}, ErrNoTicket
	}
	return parsed, nil
}

func (c *Client) postMode(ctx context.Context, mode string, payload map[string]any, out any) error {
	now := time.Now()
	scriptID, err := c.pool.Pick(now)
	if err != nil {
		return err
	}
	reqPayload := map[string]any{
		"auth_key": c.authKey,
		"mode":     mode,
	}
	for k, v := range payload {
		reqPayload[k] = v
	}
	body, err := json.Marshal(reqPayload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, buildScriptURL(c.gasHost, scriptID), bytes.NewReader(body))
	if err != nil {
		return err
	}
	if !isAbsoluteScriptURL(scriptID) {
		req.Host = c.gasHost
	}
	req.Header.Set("Content-Type", "application/json")
	if c.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.timeout)
		defer cancel()
		req = req.WithContext(ctx)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		c.pool.Report(scriptID, 0, err, time.Now())
		return err
	}
	defer resp.Body.Close()
	respData, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		c.pool.Report(scriptID, resp.StatusCode, err, time.Now())
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		c.pool.Report(scriptID, resp.StatusCode, nil, time.Now())
		return fmt.Errorf("gas %s returned status %d", mode, resp.StatusCode)
	}
	if err := json.Unmarshal(respData, out); err != nil {
		c.pool.Report(scriptID, resp.StatusCode, err, time.Now())
		return err
	}
	c.pool.Report(scriptID, resp.StatusCode, nil, time.Now())
	return nil
}

func (c *Client) SnapshotPool() (total, active, cooldown int) {
	return c.pool.Snapshot(time.Now())
}

func buildScriptURL(gasHost, scriptID string) string {
	if strings.HasPrefix(scriptID, "http://") || strings.HasPrefix(scriptID, "https://") {
		return scriptID
	}
	host := strings.TrimSpace(gasHost)
	if host == "" {
		host = "script.google.com"
	}
	return fmt.Sprintf("https://%s/macros/s/%s/exec", host, scriptID)
}

func buildFrontedTransport(base http.RoundTripper, gasHost, googleIP, frontSNI string, verifySSL bool, timeout time.Duration) http.RoundTripper {
	baseTransport, _ := base.(*http.Transport)
	if baseTransport == nil {
		baseTransport = http.DefaultTransport.(*http.Transport).Clone()
	} else {
		baseTransport = baseTransport.Clone()
	}
	if timeout > 0 {
		baseTransport.ResponseHeaderTimeout = timeout
	}
	if googleIP != "" {
		matchHost := gasHost
		if h, _, err := net.SplitHostPort(gasHost); err == nil {
			matchHost = h
		}
		dialer := &net.Dialer{Timeout: timeout}
		baseTransport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return dialer.DialContext(ctx, network, addr)
			}
			if strings.EqualFold(host, matchHost) {
				return dialer.DialContext(ctx, network, net.JoinHostPort(googleIP, port))
			}
			return dialer.DialContext(ctx, network, addr)
		}
	}
	tlsServerName := frontSNI
	if tlsServerName == "" {
		tlsServerName = gasHost
	}
	if baseTransport.TLSClientConfig == nil {
		baseTransport.TLSClientConfig = &tls.Config{}
	} else {
		baseTransport.TLSClientConfig = baseTransport.TLSClientConfig.Clone()
	}
	baseTransport.TLSClientConfig.ServerName = tlsServerName
	baseTransport.TLSClientConfig.InsecureSkipVerify = !verifySSL
	return baseTransport
}

func isAbsoluteScriptURL(scriptID string) bool {
	trimmed := strings.TrimSpace(scriptID)
	if trimmed == "" {
		return false
	}
	u, err := url.Parse(trimmed)
	return err == nil && u.Scheme != "" && u.Host != ""
}
