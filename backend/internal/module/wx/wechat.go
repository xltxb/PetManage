package wx

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// SessionExchanger turns a mini-program login code into the user's openid
// (WeChat's code2Session).
type SessionExchanger interface {
	Exchange(appID, secret, code string) (openID string, err error)
}

// HTTPExchanger calls WeChat's jscode2session API.
type HTTPExchanger struct {
	BaseURL string // https://api.weixin.qq.com in production
	Client  *http.Client
}

// NewHTTPExchanger returns an exchanger for the given API base URL.
func NewHTTPExchanger(baseURL string) *HTTPExchanger {
	return &HTTPExchanger{BaseURL: baseURL, Client: &http.Client{Timeout: 5 * time.Second}}
}

func (e *HTTPExchanger) Exchange(appID, secret, code string) (string, error) {
	q := url.Values{}
	q.Set("appid", appID)
	q.Set("secret", secret)
	q.Set("js_code", code)
	q.Set("grant_type", "authorization_code")
	resp, err := e.Client.Get(e.BaseURL + "/sns/jscode2session?" + q.Encode())
	if err != nil {
		return "", fmt.Errorf("code2session: %w", err)
	}
	defer resp.Body.Close()
	var body struct {
		OpenID  string `json:"openid"`
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", fmt.Errorf("code2session: bad response: %w", err)
	}
	if body.ErrCode != 0 || body.OpenID == "" {
		return "", fmt.Errorf("code2session: errcode %d %s", body.ErrCode, body.ErrMsg)
	}
	return body.OpenID, nil
}
