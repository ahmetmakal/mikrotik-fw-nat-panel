package mikrotik

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Client struct {
	baseURL    string
	username   string
	password   string
	httpClient *http.Client
}

type Config struct {
	URL         string
	Username    string
	Password    string
	InsecureTLS bool
	Timeout     time.Duration
}

func New(cfg Config) (*Client, error) {
	u := strings.TrimRight(strings.TrimSpace(cfg.URL), "/")
	if u == "" {
		return nil, fmt.Errorf("mikrotik url required")
	}
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		u = "https://" + u
	}
	timeout := cfg.Timeout
	if timeout == 0 {
		timeout = 15 * time.Second
	}
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: cfg.InsecureTLS}, //nolint:gosec
	}
	return &Client{
		baseURL:  u,
		username: cfg.Username,
		password: cfg.Password,
		httpClient: &http.Client{
			Timeout:   timeout,
			Transport: tr,
		},
	}, nil
}

type Identity struct {
	Name string `json:"name"`
}

type Resource struct {
	Version  string `json:"version"`
	Platform string `json:"platform"`
	Board    string `json:"board-name"`
	Uptime   string `json:"uptime"`
}

type NatRule map[string]any
type FilterRule map[string]any
type AddressListEntry map[string]any

func (c *Client) Identity() (Identity, error) {
	var out Identity
	err := c.get("/rest/system/identity", &out)
	return out, err
}

func (c *Client) Resource() (Resource, error) {
	var out Resource
	err := c.get("/rest/system/resource", &out)
	return out, err
}

func (c *Client) ListNAT() ([]NatRule, error) {
	var out []NatRule
	err := c.get("/rest/ip/firewall/nat", &out)
	return out, err
}

func (c *Client) AddNAT(fields map[string]any) (NatRule, error) {
	var out NatRule
	err := c.put("/rest/ip/firewall/nat", fields, &out)
	return out, err
}

func (c *Client) PatchNAT(id string, fields map[string]any) error {
	return c.patch("/rest/ip/firewall/nat/"+encodeROSID(id), fields, nil)
}

func (c *Client) DeleteNAT(id string) error {
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("nat rule id required")
	}
	// RouterOS REST: remove via command endpoint (DELETE+PathEscape is unreliable with *ids)
	err := c.do(http.MethodPost, "/rest/ip/firewall/nat/remove", map[string]any{
		"numbers": id,
	}, nil)
	if err == nil {
		return nil
	}
	// Fallback: .id form
	if err2 := c.do(http.MethodPost, "/rest/ip/firewall/nat/remove", map[string]any{
		".id": id,
	}, nil); err2 == nil {
		return nil
	}
	// Last resort: DELETE path (some firmware builds)
	if err3 := c.delete("/rest/ip/firewall/nat/" + encodeROSID(id)); err3 == nil {
		return nil
	}
	return err
}

func encodeROSID(id string) string {
	// Keep '*' readable for RouterOS while escaping other reserved chars.
	var b strings.Builder
	for _, r := range id {
		switch r {
		case '*':
			b.WriteByte('*')
		case '/', '?', '#', '[', ']':
			b.WriteString(url.PathEscape(string(r)))
		default:
			if r <= 0x20 || r >= 0x7f {
				b.WriteString(url.PathEscape(string(r)))
			} else {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}

// MoveNAT moves rule id to the position of destination (RouterOS move semantics).
func (c *Client) MoveNAT(id, destination string) error {
	return c.do(http.MethodPost, "/rest/ip/firewall/nat/move", map[string]any{
		"numbers":     id,
		"destination": destination,
	}, nil)
}

type AddressEntry map[string]any

func (c *Client) ListAddresses() ([]AddressEntry, error) {
	var out []AddressEntry
	err := c.get("/rest/ip/address", &out)
	return out, err
}

// InterfaceIP returns the first address on iface (without CIDR prefix).
func InterfaceIP(addresses []AddressEntry, iface string) string {
	iface = strings.TrimSpace(iface)
	for _, a := range addresses {
		if !strings.EqualFold(Str(a, "interface"), iface) {
			continue
		}
		addr := Str(a, "address")
		if addr == "" {
			continue
		}
		return strings.SplitN(addr, "/", 2)[0]
	}
	return ""
}

func (c *Client) ListFilter() ([]FilterRule, error) {
	var out []FilterRule
	err := c.get("/rest/ip/firewall/filter", &out)
	return out, err
}

func (c *Client) AddFilter(fields map[string]any) (FilterRule, error) {
	var out FilterRule
	err := c.put("/rest/ip/firewall/filter", fields, &out)
	return out, err
}

func (c *Client) ListAddressList() ([]AddressListEntry, error) {
	var out []AddressListEntry
	err := c.get("/rest/ip/firewall/address-list", &out)
	return out, err
}

func (c *Client) AddAddressList(fields map[string]any) (AddressListEntry, error) {
	var out AddressListEntry
	err := c.put("/rest/ip/firewall/address-list", fields, &out)
	return out, err
}

func (c *Client) DisableTelnet() error {
	return c.patch("/rest/ip/service/telnet", map[string]any{"disabled": "true"}, nil)
}

func (c *Client) get(path string, dest any) error {
	return c.do(http.MethodGet, path, nil, dest)
}

func (c *Client) put(path string, body any, dest any) error {
	return c.do(http.MethodPut, path, body, dest)
}

func (c *Client) patch(path string, body any, dest any) error {
	return c.do(http.MethodPatch, path, body, dest)
}

func (c *Client) delete(path string) error {
	return c.do(http.MethodDelete, path, nil, nil)
}

func (c *Client) do(method, path string, body any, dest any) error {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.baseURL+path, rdr)
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.username, c.password)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		return fmt.Errorf("mikrotik %s %s: %s — %s", method, path, resp.Status, strings.TrimSpace(string(data)))
	}
	if dest == nil || len(data) == 0 || string(data) == "null" {
		return nil
	}
	if err := json.Unmarshal(data, dest); err != nil {
		return fmt.Errorf("decode %s: %w (%s)", path, err, truncate(string(data), 200))
	}
	return nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func Str(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return fmt.Sprintf("%.0f", t)
	case bool:
		if t {
			return "true"
		}
		return "false"
	default:
		return fmt.Sprint(t)
	}
}
