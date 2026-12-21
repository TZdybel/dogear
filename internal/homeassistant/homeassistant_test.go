package homeassistant

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const token = "ha-secret-token-123"

type call struct {
	Path string
	Auth string
	Body map[string]any
}

// fakeHA records the calls and answers each with the next status.
func fakeHA(t *testing.T, statuses ...int) (*httptest.Server, *[]call) {
	t.Helper()
	var mu sync.Mutex
	var calls []call
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		var body map[string]any
		data, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(data, &body); err != nil {
			t.Errorf("body: %v", err)
		}
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("%s with %q", r.Method, r.Header.Get("Content-Type"))
		}
		status := http.StatusOK
		if len(calls) < len(statuses) {
			status = statuses[len(calls)]
		}
		calls = append(calls, call{r.URL.Path, r.Header.Get("Authorization"), body})
		w.WriteHeader(status)
		_, _ = io.WriteString(w, `[]`)
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

var list = List{
	Recipe: "Szarlotka",
	URL:    "https://dogear.example.com/recipes/12",
	Items: []Item{
		{Name: "mąka pszenna", Quantity: "500 g", Text: "500 g mąki pszennej"},
		{Name: "2 łyżki masła", Text: "2 łyżki masła"},
	},
}

func TestScript(t *testing.T) {
	srv, calls := fakeHA(t)
	c, err := New(srv.URL, token, "script.dogear_shopping")
	if err != nil {
		t.Fatal(err)
	}
	n, err := c.Send(context.Background(), list)
	if err != nil || n != 2 {
		t.Fatalf("%d, %v", n, err)
	}
	if len(*calls) != 1 {
		t.Fatalf("%d calls", len(*calls))
	}
	got := (*calls)[0]
	if got.Path != "/api/services/script/dogear_shopping" || got.Auth != "Bearer "+token {
		t.Errorf("%+v", got)
	}
	data, _ := json.Marshal(got.Body)
	want := `{"items":[{"name":"mąka pszenna","quantity":"500 g","text":"500 g mąki pszennej"},{"name":"2 łyżki masła","quantity":"","text":"2 łyżki masła"}],"recipe":"Szarlotka","url":"https://dogear.example.com/recipes/12"}`
	if string(data) != want {
		t.Errorf("script got\n%s\nwant\n%s", data, want)
	}
}

func TestTodo(t *testing.T) {
	srv, calls := fakeHA(t)
	c, err := New(srv.URL+"/", token, "todo.shopping_list")
	if err != nil {
		t.Fatal(err)
	}
	if n, err := c.Send(context.Background(), list); err != nil || n != 2 {
		t.Fatalf("%d, %v", n, err)
	}
	if len(*calls) != 2 {
		t.Fatalf("%d calls", len(*calls))
	}
	for _, got := range *calls {
		if got.Path != "/api/services/todo/add_item" || got.Auth != "Bearer "+token || got.Body["entity_id"] != "todo.shopping_list" {
			t.Errorf("%+v", got)
		}
	}
	if b := (*calls)[0].Body; b["item"] != "mąka pszenna" || b["description"] != "500 g" {
		t.Errorf("first item: %v", b)
	}
	if b := (*calls)[1].Body; b["item"] != "2 łyżki masła" || b["description"] != nil {
		t.Errorf("second item: %v", b)
	}
}

func TestAddressWithPath(t *testing.T) {
	srv, calls := fakeHA(t)
	c, err := New(srv.URL+"/core", token, "script.x")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Send(context.Background(), list); err != nil {
		t.Fatal(err)
	}
	if p := (*calls)[0].Path; p != "/core/api/services/script/x" {
		t.Errorf("path %q", p)
	}
}

func TestReasons(t *testing.T) {
	for status, want := range map[int]Reason{
		http.StatusUnauthorized:        Unauthorized,
		http.StatusForbidden:           Unauthorized,
		http.StatusBadRequest:          Rejected,
		http.StatusNotFound:            Rejected,
		http.StatusInternalServerError: Failed,
		http.StatusFound:               Failed, // a redirect isn't followed
	} {
		srv, calls := fakeHA(t, http.StatusOK, status)
		c, _ := New(srv.URL, token, "todo.list")
		n, err := c.Send(context.Background(), list)
		var e *Error
		if !errors.As(err, &e) || e.Reason != want || e.Status != status || e.Sent != 1 || n != 1 {
			t.Errorf("%d: %d, %v", status, n, err)
		}
		if len(*calls) != 2 {
			t.Errorf("%d: %d calls", status, len(*calls))
		}
		if strings.Contains(err.Error(), token) {
			t.Errorf("%d: the error shows the token", status)
		}
	}
}

func TestRedirectNotFollowed(t *testing.T) {
	elsewhere, calls := fakeHA(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	c, _ := New(srv.URL, token, "script.x")
	if _, err := c.Send(context.Background(), list); err == nil {
		t.Error("a redirect counted as sent")
	}
	if len(*calls) != 0 {
		t.Error("the redirect was followed")
	}
}

func TestOnlyTheConfiguredAddress(t *testing.T) {
	srv, _ := fakeHA(t)
	other, calls := fakeHA(t)
	c, _ := New(srv.URL, token, "script.x")
	// As if something swapped the address: the connection refuses it.
	c.base = other.URL
	var e *Error
	if _, err := c.Send(context.Background(), list); !errors.As(err, &e) || e.Reason != Unreachable {
		t.Errorf("another address: %v", err)
	}
	if len(*calls) != 0 {
		t.Error("another address was reached")
	}
}

func TestUnreachableAndTimeout(t *testing.T) {
	srv, _ := fakeHA(t)
	address := srv.URL
	srv.Close()
	c, _ := New(address, token, "script.x")
	var e *Error
	if _, err := c.Send(context.Background(), list); !errors.As(err, &e) || e.Reason != Unreachable {
		t.Errorf("closed: %v", err)
	}

	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(time.Second):
		}
	}))
	defer slow.Close()
	c, _ = New(slow.URL, token, "script.x")
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := c.Send(ctx, list); !errors.As(err, &e) || e.Reason != Timeout {
		t.Errorf("slow: %v", err)
	}
}

func TestNew(t *testing.T) {
	for _, c := range []struct{ address, token, entity string }{
		{"192.168.1.10:8123", token, "script.x"},
		{"ftp://192.168.1.10", token, "script.x"},
		{"http://", token, "script.x"},
		{"http://user:pass@ha.local:8123", token, "script.x"},
		{"http://ha.local:8123/?a=b", token, "script.x"},
		{"http://ha.local:8123", "", "script.x"},
		{"http://ha.local:8123", token, "light.kitchen"},
		{"http://ha.local:8123", token, "script.Shopping"},
		{"http://ha.local:8123", token, "todo.list/../x"},
		{"http://ha.local:8123", token, "script."},
	} {
		if _, err := New(c.address, c.token, c.entity); err == nil {
			t.Errorf("%+v: accepted", c)
		} else if strings.Contains(err.Error(), token) {
			t.Errorf("%+v: the error shows the token", c)
		}
	}
	for _, e := range []string{"script.dogear_shopping", "todo.shopping_list", "todo.bring_2"} {
		if !ValidEntity(e) {
			t.Errorf("%s refused", e)
		}
	}
	if _, err := New(AppURL, token, "todo.list"); err != nil {
		t.Errorf("inside Home Assistant: %v", err)
	}
}
