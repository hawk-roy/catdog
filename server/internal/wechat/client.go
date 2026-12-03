package wechat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/hawk-roy/catdog/server/internal/auth"
)

const (
	apiBase         = "https://api.weixin.qq.com"
	sessionPath     = "/sns/jscode2session"
	stableTokenPath = "/cgi-bin/stable_token"
	phoneNumberPath = "/wxa/business/getuserphonenumber"
	maxResponseSize = 64 << 10
)

var errAccessTokenInvalid = errors.New("wechat application access token is invalid")

type Client struct {
	appID     string
	appSecret string
	baseURL   string
	http      *http.Client

	tokenLock    chan struct{}
	token        string
	tokenRefresh time.Time
}

func New(appID, appSecret string) *Client {
	return &Client{
		appID:     appID,
		appSecret: appSecret,
		baseURL:   apiBase,
		http: &http.Client{
			Timeout: 5 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		tokenLock: make(chan struct{}, 1),
	}
}

func (c *Client) OpenID(ctx context.Context, loginCode string) (string, error) {
	query := url.Values{
		"appid":      {c.appID},
		"secret":     {c.appSecret},
		"js_code":    {loginCode},
		"grant_type": {"authorization_code"},
	}
	var result struct {
		ErrCode int    `json:"errcode"`
		OpenID  string `json:"openid"`
	}
	if err := c.do(ctx, http.MethodGet, sessionPath, query, nil, &result); err != nil {
		return "", err
	}
	if err := codeExchangeError(sessionPath, result.ErrCode); err != nil {
		return "", err
	}
	if result.OpenID == "" {
		return "", errors.New("wechat login response did not include an openid")
	}
	return result.OpenID, nil
}

func (c *Client) PhoneNumber(ctx context.Context, code, openID string) (string, error) {
	if openID == "" {
		return "", errors.New("wechat phone exchange requires a verified openid")
	}
	token, err := c.accessToken(ctx, "")
	if err != nil {
		return "", err
	}
	number, err := c.exchangePhoneNumber(ctx, code, openID, token)
	if !errors.Is(err, errAccessTokenInvalid) {
		return number, err
	}
	token, err = c.accessToken(ctx, token)
	if err != nil {
		return "", err
	}
	return c.exchangePhoneNumber(ctx, code, openID, token)
}

func (c *Client) exchangePhoneNumber(ctx context.Context, code, openID, token string) (string, error) {
	query := url.Values{"access_token": {token}}
	request := struct {
		Code   string `json:"code"`
		OpenID string `json:"openid"`
	}{Code: code, OpenID: openID}
	var result struct {
		ErrCode   int `json:"errcode"`
		PhoneInfo struct {
			PurePhoneNumber string `json:"purePhoneNumber"`
			Watermark       struct {
				AppID string `json:"appid"`
			} `json:"watermark"`
		} `json:"phone_info"`
	}
	if err := c.do(ctx, http.MethodPost, phoneNumberPath, query, request, &result); err != nil {
		return "", err
	}
	switch result.ErrCode {
	case 40001, 42001:
		return "", errAccessTokenInvalid
	}
	if err := codeExchangeError(phoneNumberPath, result.ErrCode); err != nil {
		return "", err
	}
	if result.PhoneInfo.Watermark.AppID != c.appID {
		return "", errors.New("wechat phone response has an invalid appid watermark")
	}
	if result.PhoneInfo.PurePhoneNumber == "" {
		return "", errors.New("wechat phone response did not include a phone number")
	}
	return result.PhoneInfo.PurePhoneNumber, nil
}

func (c *Client) accessToken(ctx context.Context, rejectedToken string) (string, error) {
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case c.tokenLock <- struct{}{}:
		defer func() { <-c.tokenLock }()
	}
	startedAt := time.Now()
	if c.token != rejectedToken && startedAt.Before(c.tokenRefresh) {
		return c.token, nil
	}
	if rejectedToken != "" && rejectedToken == c.token {
		c.token = ""
		c.tokenRefresh = time.Time{}
	}

	request := struct {
		GrantType string `json:"grant_type"`
		AppID     string `json:"appid"`
		Secret    string `json:"secret"`
	}{GrantType: "client_credential", AppID: c.appID, Secret: c.appSecret}
	var result struct {
		ErrCode     int    `json:"errcode"`
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := c.do(ctx, http.MethodPost, stableTokenPath, nil, request, &result); err != nil {
		return "", err
	}
	if result.ErrCode != 0 {
		return "", fmt.Errorf("wechat %s returned error code %d", stableTokenPath, result.ErrCode)
	}
	if result.AccessToken == "" || result.ExpiresIn <= 0 {
		return "", errors.New("wechat token response did not include a valid token and expiry")
	}
	lifetime := time.Duration(min(result.ExpiresIn, 7200)) * time.Second
	c.token = result.AccessToken
	c.tokenRefresh = startedAt.Add(lifetime - min(30*time.Second, lifetime/10))
	return c.token, nil
}

func (c *Client) do(ctx context.Context, method, path string, query url.Values, body, result any) error {
	endpoint := c.baseURL + path
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}
	var payload io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("wechat %s: could not encode JSON request", path)
		}
		payload = bytes.NewReader(data)
	}
	request, err := http.NewRequestWithContext(ctx, method, endpoint, payload)
	if err != nil {
		return fmt.Errorf("wechat %s: could not build request", path)
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := c.http.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// Transport errors can contain the complete URL and its credentials.
		return fmt.Errorf("wechat %s: HTTP request failed", path)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("wechat %s returned HTTP %d", path, response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponseSize+1))
	if err != nil {
		return fmt.Errorf("wechat %s: could not read response", path)
	}
	if len(data) > maxResponseSize || json.Unmarshal(data, result) != nil {
		return fmt.Errorf("wechat %s returned invalid JSON", path)
	}
	return nil
}

func codeExchangeError(path string, code int) error {
	switch code {
	case 0:
		return nil
	case 40029, 40163:
		return auth.ErrWeChatCodeInvalid
	default:
		return fmt.Errorf("wechat %s returned error code %d", path, code)
	}
}
