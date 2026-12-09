package geocode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	tencentEndpoint = "https://apis.map.qq.com/ws/geocoder/v1/"
	maxResponseSize = 64 << 10
)

type tencentClient struct {
	key  string
	http *http.Client
}

// NewTencent resolves a GCJ-02 latitude and longitude into an address. A blank key disables lookup.
func NewTencent(key string) func(context.Context, float64, float64) (string, error) {
	return newTencent(key, nil)
}

func newTencent(key string, transport http.RoundTripper) func(context.Context, float64, float64) (string, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil
	}
	client := tencentClient{
		key: key,
		http: &http.Client{
			Timeout:   2 * time.Second,
			Transport: transport,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
	return client.lookup
}

func (c tencentClient) lookup(ctx context.Context, latitude, longitude float64) (string, error) {
	if !(latitude >= -90 && latitude <= 90 && longitude >= -180 && longitude <= 180) {
		return "", errors.New("tencent geocoder requires valid coordinates")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	location := strconv.FormatFloat(latitude, 'f', 6, 64) + "," + strconv.FormatFloat(longitude, 'f', 6, 64)
	query := url.Values{"key": {c.key}, "location": {location}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, tencentEndpoint+"?"+query.Encode(), nil)
	if err != nil {
		return "", errors.New("could not build tencent geocoder request")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return "", errors.New("tencent geocoder request timed out")
		}
		return "", errors.New("tencent geocoder request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("tencent geocoder returned HTTP status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize+1))
	if err != nil || len(body) > maxResponseSize {
		return "", errors.New("could not read tencent geocoder response")
	}
	var result struct {
		Status *int `json:"status"`
		Result struct {
			Address   string `json:"address"`
			Formatted struct {
				Standard  string `json:"standard_address"`
				Recommend string `json:"recommend"`
			} `json:"formatted_addresses"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &result); err != nil || result.Status == nil {
		return "", errors.New("invalid tencent geocoder response")
	}
	if *result.Status != 0 {
		return "", fmt.Errorf("tencent geocoder returned API status %d", *result.Status)
	}
	for _, value := range []string{result.Result.Formatted.Standard, result.Result.Formatted.Recommend, result.Result.Address} {
		if address := strings.TrimSpace(value); address != "" {
			return address, nil
		}
	}
	return "", errors.New("tencent geocoder response has no address")
}
