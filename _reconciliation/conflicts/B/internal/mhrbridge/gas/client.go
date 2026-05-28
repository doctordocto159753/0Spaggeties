package gas

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"falafel/internal/transport"
)

type Client struct {
	httpClient *http.Client
	pool       *ScriptPool
	gasHost    string
	authKey    string
	timeout    time.Duration
}

type bootstrapRequest struct {
	AuthKey    string `json:"auth_key"`
	TargetHost string `json:"target_host"`
	TargetPort int    `json:"target_port"`
	Mode       string `json:"mode"`
}

type bootstrapResponse struct {
	Ticket string `json:"ticket"`
}

func NewClient(httpClient *http.Client, pool *ScriptPool, gasHost, authKey string, timeout time.Duration) (*Client, error) {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: timeout}
	}
	if pool == nil {
		return nil, fmt.Errorf("gas client requires script pool")
	}
	if strings.TrimSpace(authKey) == "" {
		return nil, fmt.Errorf("gas client requires auth key")
	}
	return &Client{
		httpClient: httpClient,
		pool:       pool,
		gasHost:    strings.TrimSpace(gasHost),
		authKey:    authKey,
		timeout:    timeout,
	}, nil
}

func (c *Client) BootstrapTicket(ctx context.Context, target transport.Target) (string, error) {
	now := time.Now()
	scriptID, err := c.pool.Pick(now)
	if err != nil {
		return "", err
	}
	reqPayload := bootstrapRequest{
		AuthKey:    c.authKey,
		TargetHost: target.Host,
		TargetPort: target.Port,
		Mode:       "bootstrap_worker",
	}
	body, err := json.Marshal(reqPayload)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, buildScriptURL(c.gasHost, scriptID), bytes.NewReader(body))
	if err != nil {
		return "", err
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
		return "", err
	}
	defer resp.Body.Close()
	respData, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		c.pool.Report(scriptID, resp.StatusCode, err, time.Now())
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		c.pool.Report(scriptID, resp.StatusCode, nil, time.Now())
		return "", fmt.Errorf("gas bootstrap returned status %d", resp.StatusCode)
	}
	var parsed bootstrapResponse
	if err := json.Unmarshal(respData, &parsed); err != nil {
		c.pool.Report(scriptID, resp.StatusCode, err, time.Now())
		return "", err
	}
	if strings.TrimSpace(parsed.Ticket) == "" {
		c.pool.Report(scriptID, resp.StatusCode, ErrNoTicket, time.Now())
		return "", ErrNoTicket
	}
	c.pool.Report(scriptID, resp.StatusCode, nil, time.Now())
	return parsed.Ticket, nil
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
