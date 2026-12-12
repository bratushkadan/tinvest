package tinvest

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type clientRoundTripFunc func(*http.Request) (*http.Response, error)

func (f clientRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type opaqueTransportError struct {
	cause error
}

func (e opaqueTransportError) Error() string { return "transport failed" }
func (e opaqueTransportError) Unwrap() error { return e.cause }

type failingResponseReader struct {
	err error
}

func (r failingResponseReader) Read([]byte) (int, error) { return 0, r.err }

func TestClientTransportErrorRedaction(t *testing.T) {
	const token = "test-only-access-token"
	secret := errors.New(token)
	for _, tt := range []struct {
		name     string
		read     bool
		sentinel error
	}{
		{name: "send"},
		{name: "read", read: true},
		{name: "cancel", sentinel: context.Canceled},
		{name: "deadline", read: true, sentinel: context.DeadlineExceeded},
	} {
		t.Run(tt.name, func(t *testing.T) {
			transportErr := opaqueTransportError{cause: errors.Join(secret, tt.sentinel)}
			transport := clientRoundTripFunc(func(r *http.Request) (*http.Response, error) {
				defer func() { _ = r.Body.Close() }()
				if tt.read {
					return &http.Response{
						StatusCode: http.StatusOK,
						Body:       io.NopCloser(failingResponseReader{err: transportErr}),
					}, nil
				}
				return nil, transportErr
			})
			client, err := NewClient(token, WithHTTPClient(&http.Client{Transport: transport}))
			if err != nil {
				t.Fatal(err)
			}
			err = client.post(context.Background(), "InstrumentsService/GetAssets", struct{}{}, &struct{}{})
			if err == nil || (tt.sentinel != nil && !errors.Is(err, tt.sentinel)) {
				t.Fatalf("expected transport error with sentinel %v, got %v", tt.sentinel, err)
			}
			if strings.Contains(err.Error(), token) || errors.Is(err, secret) {
				t.Fatal("error exposed token through its message or unwrap chain")
			}
		})
	}
}

func TestClient(t *testing.T) {
	const token = "test-only-access-token"
	const method = "InstrumentsService/GetAssets"
	newResponseClient := func(t *testing.T, status int, body string) *Client {
		t.Helper()
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost || r.URL.Path != "/rest/tinkoff.public.invest.api.contract.v1."+method {
				t.Errorf("request = %s %s", r.Method, r.URL.Path)
			}
			if r.Header.Get("Authorization") != "Bearer "+token || r.Header.Get("Content-Type") != "application/json" {
				t.Error("unexpected authorization or content type")
			}
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}))
		t.Cleanup(server.Close)
		client, err := NewClient(token, WithBaseURL(server.URL+"/rest/"), WithHTTPClient(server.Client()))
		if err != nil {
			t.Fatal(err)
		}
		return client
	}

	t.Run("POST", func(t *testing.T) {
		client := newResponseClient(t, http.StatusOK, `{"result":"ok"}`)
		var response struct {
			Result string `json:"result"`
		}
		err := client.post(context.Background(), method, struct{}{}, &response)
		if err != nil || response.Result != "ok" {
			t.Fatalf("response = %+v, error = %v", response, err)
		}
	})
	t.Run("blank token", func(t *testing.T) {
		if _, err := NewClient(" "); err == nil {
			t.Fatal("accepted blank token")
		}
	})
	t.Run("cancelled context", func(t *testing.T) {
		client := newResponseClient(t, http.StatusOK, `{}`)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		err := client.post(ctx, method, struct{}{}, &struct{}{})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled request error = %v", err)
		}
	})
	t.Run("unauthorized", func(t *testing.T) {
		client := newResponseClient(t, http.StatusUnauthorized, `{"message":"Invalid token `+token+`"}`)
		err := client.post(context.Background(), method, struct{}{}, &struct{}{})
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected HTTP 401 APIError, got %T", err)
		}
		if strings.Contains(err.Error(), token) {
			t.Fatal("error disclosed token")
		}
	})
	t.Run("invalid JSON", func(t *testing.T) {
		for _, body := range []string{`{"result":`, `{}{}`, " null "} {
			client := newResponseClient(t, http.StatusOK, body)
			if err := client.post(context.Background(), method, struct{}{}, &struct{}{}); err == nil {
				t.Errorf("accepted response %q", body)
			}
		}
	})
	t.Run("redirect", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/redirected" {
				t.Error("client followed a redirect")
				return
			}
			http.Redirect(w, r, "/redirected", http.StatusTemporaryRedirect)
		}))
		t.Cleanup(server.Close)
		client, err := NewClient(token, WithBaseURL(server.URL), WithHTTPClient(server.Client()))
		if err != nil {
			t.Fatal(err)
		}
		err = client.post(context.Background(), method, struct{}{}, &struct{}{})
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusTemporaryRedirect {
			t.Fatalf("expected HTTP 307 APIError, got %v", err)
		}
	})
}
