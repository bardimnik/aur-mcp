package rpc

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newTestClient(ts *httptest.Server) *Client {
	return &Client{BaseURL: ts.URL, HTTP: ts.Client(), UserAgent: "aur-mcp/test"}
}

func TestSearchRequestAndParse(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.EscapedPath() != "/search/gtk+theme" {
			t.Errorf("path = %q, want %q", r.URL.EscapedPath(), "/search/gtk+theme")
		}
		if got := r.URL.Query().Get("by"); got != "name-desc" {
			t.Errorf("by = %q, want %q", got, "name-desc")
		}
		if got := r.Header.Get("User-Agent"); got != "aur-mcp/test" {
			t.Errorf("User-Agent = %q, want %q", got, "aur-mcp/test")
		}
		if got := r.Header.Get("Accept"); got != "application/json" {
			t.Errorf("Accept = %q, want %q", got, "application/json")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":5,"type":"search","resultcount":1,"results":[{"Name":"gtk-theme","Version":"1-1","Maintainer":"alice","NumVotes":3}]}`))
	}))
	defer ts.Close()

	pkgs, err := newTestClient(ts).Search(context.Background(), "gtk+theme", "name-desc")
	if err != nil {
		t.Fatalf("Search returned error: %v", err)
	}
	if len(pkgs) != 1 {
		t.Fatalf("len(pkgs) = %d, want 1", len(pkgs))
	}
	if pkgs[0].Name != "gtk-theme" {
		t.Errorf("Name = %q, want %q", pkgs[0].Name, "gtk-theme")
	}
	if pkgs[0].Maintainer == nil || *pkgs[0].Maintainer != "alice" {
		t.Errorf("Maintainer = %v, want pointer to %q", pkgs[0].Maintainer, "alice")
	}
	if pkgs[0].NumVotes != 3 {
		t.Errorf("NumVotes = %d, want 3", pkgs[0].NumVotes)
	}
}

func TestInfoQuery(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/info" {
			t.Errorf("path = %q, want %q", r.URL.Path, "/info")
		}
		got := r.URL.Query()["arg[]"]
		want := []string{"yay", "paru"}
		if len(got) != len(want) {
			t.Fatalf("arg[] = %v, want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("arg[][%d] = %q, want %q", i, got[i], want[i])
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":5,"type":"info","resultcount":0,"results":[]}`))
	}))
	defer ts.Close()

	if _, err := newTestClient(ts).Info(context.Background(), []string{"yay", "paru"}); err != nil {
		t.Fatalf("Info returned error: %v", err)
	}
}

func TestEmptyResultsNotNull(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"empty array", `{"version":5,"type":"search","resultcount":0,"results":[]}`},
		{"results field omitted", `{"version":5,"type":"search","resultcount":0}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tt.body))
			}))
			defer ts.Close()

			pkgs, err := newTestClient(ts).Search(context.Background(), "nonexistent", "name")
			if err != nil {
				t.Fatalf("Search returned error: %v", err)
			}
			if pkgs == nil {
				t.Fatal("pkgs is nil, want non-nil empty slice")
			}
			if len(pkgs) != 0 {
				t.Fatalf("len(pkgs) = %d, want 0", len(pkgs))
			}
		})
	}
}

func TestRPCErrorType(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":5,"type":"error","resultcount":0,"results":[],"error":"Incorrect by field specified."}`))
	}))
	defer ts.Close()

	_, err := newTestClient(ts).Search(context.Background(), "gtk", "bogus")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "Incorrect by field specified.") {
		t.Errorf("error = %q, want it to contain %q", err, "Incorrect by field specified.")
	}
}

func TestRPCErrorTypeEmptyError(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":5,"type":"error","resultcount":0,"results":[]}`))
	}))
	defer ts.Close()

	_, err := newTestClient(ts).Search(context.Background(), "gtk", "name")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "aur rpc: server returned error") {
		t.Errorf("error = %q, want it to contain %q", err, "aur rpc: server returned error")
	}
}

func TestBadStatus(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "service unavailable", http.StatusServiceUnavailable)
	}))
	defer ts.Close()

	_, err := newTestClient(ts).Search(context.Background(), "gtk", "name")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "503") {
		t.Errorf("error = %q, want it to contain %q", err, "503")
	}
}

func TestBadStatusBodyTruncated(t *testing.T) {
	longBody := strings.Repeat("x", 2000)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(longBody))
	}))
	defer ts.Close()

	_, err := newTestClient(ts).Search(context.Background(), "gtk", "name")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), strings.Repeat("x", 512)) {
		t.Error("error does not contain the 512-byte body excerpt")
	}
	if strings.Contains(err.Error(), strings.Repeat("x", 513)) {
		t.Errorf("error contains more than 512 body bytes: %d", strings.Count(err.Error(), "x"))
	}
}

func TestNewDefaultUserAgent(t *testing.T) {
	if got := New("").UserAgent; got != "aur-mcp/dev" {
		t.Errorf("UserAgent = %q, want %q", got, "aur-mcp/dev")
	}
	if got := New("v1.2.3").UserAgent; got != "aur-mcp/v1.2.3" {
		t.Errorf("UserAgent = %q, want %q", got, "aur-mcp/v1.2.3")
	}
}

func TestNilHTTPClientGetsTimeout(t *testing.T) {
	c := &Client{}
	if got := c.httpClient().Timeout; got != 15*time.Second {
		t.Errorf("timeout = %v, want %v", got, 15*time.Second)
	}
	custom := &http.Client{Timeout: time.Second}
	if got := (&Client{HTTP: custom}).httpClient(); got != custom {
		t.Error("httpClient did not return the configured client")
	}
}

func TestInvalidJSON(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("{"))
	}))
	defer ts.Close()

	if _, err := newTestClient(ts).Search(context.Background(), "gtk", "name"); err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestResponseLimit(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":5,"type":"info","resultcount":1,"results":[{"Name":"` + strings.Repeat("a", 9<<20) + `"}]}`))
	}))
	defer ts.Close()

	_, err := newTestClient(ts).Info(context.Background(), []string{"yay"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "response too large") {
		t.Errorf("error = %q, want it to contain %q", err, "response too large")
	}
}
