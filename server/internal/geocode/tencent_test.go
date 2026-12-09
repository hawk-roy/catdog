package geocode

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"testing"
)

func TestTencentLookup(t *testing.T) {
	const key = "fixture-key"
	for _, tt := range []struct {
		name string
		body string
		want string
	}{
		{"standard", `{"status":0,"result":{"address":"普通地址","formatted_addresses":{"standard_address":"  标准地址  ","recommend":"推荐地址"}}}`, "标准地址"},
		{"recommend", `{"status":0,"result":{"address":"普通地址","formatted_addresses":{"standard_address":" ","recommend":"推荐地址"}}}`, "推荐地址"},
		{"base", `{"status":0,"result":{"address":"普通地址"}}`, "普通地址"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			lookup := newTencent(key, roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if req.Method != http.MethodGet || req.URL.Scheme != "https" || req.URL.Host != "apis.map.qq.com" || req.URL.Path != "/ws/geocoder/v1/" {
					t.Error("unexpected Tencent endpoint or method")
				}
				q := req.URL.Query()
				if len(q) != 2 || q.Get("key") != key || q.Get("location") != "39.984154,116.307490" {
					t.Error("request should contain only Tencent key and ordered GCJ-02 center coordinates")
				}
				return response(http.StatusOK, tt.body), nil
			}))
			if got, err := lookup(t.Context(), 39.984154, 116.307490); err != nil || got != tt.want {
				t.Fatalf("lookup = %q, %v, want %q", got, err, tt.want)
			}
		})
	}
}

func TestTencentLookupRejectsInvalidResults(t *testing.T) {
	const privateValue = "upstream-echo"
	for _, tt := range []struct {
		name string
		code int
		body string
	}{
		{"HTTP failure", http.StatusServiceUnavailable, privateValue},
		{"API failure", http.StatusOK, `{"status":120,"message":"` + privateValue + `"}`},
		{"invalid JSON", http.StatusOK, privateValue},
		{"trailing content", http.StatusOK, `{"status":0,"result":{"address":"test"}}` + privateValue},
		{"missing status", http.StatusOK, `{"result":{"address":"test"}}`},
		{"missing address", http.StatusOK, `{"status":0,"result":{"address":" "}}`},
		{"oversized payload", http.StatusOK, strings.Repeat("a", maxResponseSize+1)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			lookup := newTencent("fixture-key", roundTripFunc(func(*http.Request) (*http.Response, error) {
				return response(tt.code, tt.body), nil
			}))
			got, err := lookup(t.Context(), 1, 2)
			if got != "" || err == nil || strings.Contains(err.Error(), privateValue) {
				t.Fatalf("lookup = %q, %v, want sanitized failure", got, err)
			}
		})
	}
}

func TestTencentLookupDoesNotFollowRedirectOrPropagateRequestData(t *testing.T) {
	const key = "fixture-key"
	const latitude, longitude = 39.984154, 116.307490
	calls := 0
	lookup := newTencent(key, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		res := response(http.StatusFound, "")
		res.Header.Set("Location", "https://example.invalid/redirect?"+req.URL.RawQuery)
		return res, nil
	}))
	if _, err := lookup(t.Context(), latitude, longitude); err == nil || calls != 1 {
		t.Fatalf("lookup error = %v, requests = %d, want redirect rejection", err, calls)
	}
	lookup = newTencent(key, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return nil, fmt.Errorf("fixture transport failure for %s", req.URL)
	}))
	if _, err := lookup(t.Context(), latitude, longitude); err == nil || strings.Contains(err.Error(), key) || strings.Contains(err.Error(), "39.984154") {
		t.Fatalf("lookup error = %v, want no key or coordinates", err)
	}
}

func TestTencentLookupAvailabilityAndCancellation(t *testing.T) {
	if NewTencent(" \t") != nil {
		t.Fatal("blank key enabled lookup")
	}
	lookup := newTencent("fixture-key", roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid or canceled lookup should not reach transport")
		return nil, nil
	}))
	if _, err := lookup(t.Context(), math.NaN(), 116); err == nil {
		t.Fatal("nonfinite coordinates accepted")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := lookup(ctx, 39, 116); !errors.Is(err, context.Canceled) {
		t.Fatalf("lookup error = %v, want context cancellation", err)
	}
}

func TestTencentLookupReportsTimeout(t *testing.T) {
	lookup := newTencent("fixture-key", roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, context.DeadlineExceeded
	}))
	if _, err := lookup(t.Context(), 39, 116); err == nil || err.Error() != "tencent geocoder request timed out" {
		t.Fatalf("lookup error = %v, want sanitized timeout", err)
	}
}

func response(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}
