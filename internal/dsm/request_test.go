package dsm

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestTransportErrorHidesSessionID(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close() // nothing listens: the request fails in transport, with its URL in the error
	c := NewClient(context.Background(), &Config{URL: "http://" + addr, User: "u"})
	c.sid = "SECRETSID123"
	err = c.FSPutBytes([]byte("x"), "f", "/docker", false, true) // an upload: params in the URL
	if err == nil {
		t.Fatal("expected a transport error")
	}
	if strings.Contains(err.Error(), "SECRETSID123") {
		t.Errorf("session id in error: %v", err)
	}
}

func TestUploadSendsSessionAsCookie(t *testing.T) {
	var gotURL, gotCookie string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotURL = r.URL.String()
		if ck, err := r.Cookie("id"); err == nil {
			gotCookie = ck.Value
		}
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer srv.Close()
	c := NewClient(context.Background(), &Config{URL: srv.URL, User: "u"})
	c.sid = "SECRETSID123"
	if err := c.FSPutBytes([]byte("x"), "f", "/docker", false, true); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(gotURL, "SECRETSID123") || gotCookie != "SECRETSID123" {
		t.Errorf("url %q, cookie %q: the session belongs in the cookie, not the URL", gotURL, gotCookie)
	}
}

// A NAS with a self-signed or expired certificate: refused unless Insecure.
func TestInsecureTLS(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer srv.Close()
	for _, insecure := range []bool{false, true} {
		c := NewClient(context.Background(), &Config{URL: srv.URL, User: "u", Insecure: insecure})
		for _, slow := range []bool{false, true} { // both clients: calls, and imports and uploads
			resp, err := c.request(context.Background(), url.Values{"api": {"SYNO.API.Info"}}, nil, "", 0, slow)
			if err == nil {
				resp.Body.Close()
			}
			if insecure && err != nil {
				t.Errorf("insecure, slow %v: %v", slow, err)
			}
			if !insecure && (err == nil || !strings.Contains(err.Error(), "certificate")) {
				t.Errorf("verifying, slow %v: got %v, want a certificate error", slow, err)
			}
		}
	}
}
