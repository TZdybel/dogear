// Package homeassistant sends a recipe's shopping list to Home Assistant: to
// a script, which gets the whole list, or to a to-do list, item by item.
//
// Home Assistant lives on the home network, which internal/fetch refuses on
// purpose. So this package has its own connection, which reaches only the
// address in the settings, and it can run only the one entity named there.
// Anyone at home can change both on the Settings page. Nothing else in a
// request can choose another address, action or entity.
package homeassistant

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// AppURL is where an app inside Home Assistant reaches Home Assistant, on
// the network that Home Assistant keeps for its apps.
const AppURL = "http://homeassistant:8123"

const (
	timeout   = 30 * time.Second
	maxAnswer = 64 << 10
)

// Item is one thing to buy. The JSON names are what scripts get, so they
// must not change.
type Item struct {
	Name     string `json:"name"`     // "mąka pszenna", or the whole line
	Quantity string `json:"quantity"` // "500 g", or ""
	Text     string `json:"text"`     // the whole line: "500 g mąki pszennej"
}

// List is what a script gets as its variables.
type List struct {
	Items  []Item `json:"items"`
	Recipe string `json:"recipe"` // the recipe's title
	URL    string `json:"url"`    // the recipe's address in Dogear
}

// Reason says why sending failed, for a message to people.
type Reason string

// The reasons. Each needs a translation "shopping_error_<reason>".
const (
	Unreachable  Reason = "unreachable"
	Unauthorized Reason = "unauthorized"
	Rejected     Reason = "rejected" // most often: the entity doesn't exist
	Timeout      Reason = "timeout"
	Failed       Reason = "failed"
)

// Reasons lists them all, for a test of the translations.
var Reasons = []Reason{Unreachable, Unauthorized, Rejected, Timeout, Failed}

// Error is a failed send. It holds neither the token nor anything Home
// Assistant answered, only its status code.
type Error struct {
	Reason Reason
	Status int // 0 if there was no answer
	Sent   int // items that went through before it failed
}

func (e *Error) Error() string {
	return fmt.Sprintf("home assistant: %s (status %d, %d sent)", e.Reason, e.Status, e.Sent)
}

var entityName = regexp.MustCompile(`^(script|todo)\.[a-z0-9_]+$`)

// ValidEntity reports whether entity names a script or a to-do list.
func ValidEntity(entity string) bool { return entityName.MatchString(entity) }

// CheckURL tells whether address can be Home Assistant's: http or https, a
// host, and nothing that could carry a password or change the request.
func CheckURL(address string) error {
	u, err := url.Parse(address)
	switch {
	case err != nil:
		return errors.New("not an address")
	case u.Scheme != "http" && u.Scheme != "https":
		return errors.New("must start with http:// or https://")
	case u.Hostname() == "":
		return errors.New("has no host")
	case u.User != nil, u.RawQuery != "", u.Fragment != "", u.Opaque != "":
		return errors.New("must be only the address, such as http://192.168.1.10:8123")
	}
	return nil
}

// Client sends lists to one entity in one Home Assistant.
type Client struct {
	base   string // without a slash at the end
	token  string
	entity string
	http   *http.Client
}

// New prepares a client. address is Home Assistant's, such as
// http://192.168.1.10:8123, and entity a script or a to-do list.
func New(address, token, entity string) (*Client, error) {
	if err := CheckURL(address); err != nil {
		return nil, fmt.Errorf("home assistant address %w", err)
	}
	if !ValidEntity(entity) {
		return nil, fmt.Errorf("%q is neither script.<name> nor todo.<name>", entity)
	}
	if token == "" {
		return nil, errors.New("home assistant needs a token")
	}
	u, _ := url.Parse(address)
	u.Host = strings.ToLower(u.Host)
	port := u.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[u.Scheme]
	}
	only := net.JoinHostPort(u.Hostname(), port)
	var dialer net.Dialer
	transport := &http.Transport{
		Proxy: nil, // never through a proxy from the environment
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if addr != only {
				return nil, fmt.Errorf("home assistant: %s is not the configured address", addr)
			}
			return dialer.DialContext(ctx, network, addr)
		},
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: timeout,
		MaxIdleConns:          2,
		IdleConnTimeout:       time.Minute,
	}
	return &Client{
		base:   strings.TrimRight(u.String(), "/"),
		token:  token,
		entity: entity,
		http: &http.Client{
			Transport: transport,
			Timeout:   timeout,
			// A redirect could lead anywhere; Home Assistant's API sends none.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

// Entity is the script or to-do list that lists go to.
func (c *Client) Entity() string { return c.entity }

// Send gives the list to the script, or adds its items to the to-do list
// one by one, stopping at the first that fails. It returns how many items
// went through.
func (c *Client) Send(ctx context.Context, list List) (int, error) {
	domain, object, _ := strings.Cut(c.entity, ".")
	if domain == "script" {
		// Calling the script by name waits until it has finished, so its
		// failure comes back here. The data become the script's variables.
		if err := c.call(ctx, "script/"+object, list); err != nil {
			return 0, err
		}
		return len(list.Items), nil
	}
	for i, item := range list.Items {
		data := map[string]string{"entity_id": c.entity, "item": item.Name}
		if item.Quantity != "" {
			// Bring! shows it as the item's specification.
			data["description"] = item.Quantity
		}
		if err := c.call(ctx, "todo/add_item", data); err != nil {
			var e *Error
			if errors.As(err, &e) {
				e.Sent = i
			}
			return i, err
		}
	}
	return len(list.Items), nil
}

// call runs one action through Home Assistant's REST API.
func (c *Client) call(ctx context.Context, action string, data any) error {
	body, err := json.Marshal(data)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/api/services/"+action, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		var netErr net.Error
		if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()) {
			return &Error{Reason: Timeout}
		}
		return &Error{Reason: Unreachable}
	}
	defer func() { _ = resp.Body.Close() }()
	// Read a little, so that the connection can be used again.
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxAnswer))
	switch s := resp.StatusCode; {
	case s >= 200 && s < 300:
		return nil
	case s == http.StatusUnauthorized, s == http.StatusForbidden:
		return &Error{Reason: Unauthorized, Status: s}
	case s == http.StatusBadRequest, s == http.StatusNotFound:
		return &Error{Reason: Rejected, Status: s}
	default:
		return &Error{Reason: Failed, Status: s}
	}
}
