package wx

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sync"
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

// PhoneExchanger turns a getPhoneNumber code (from a mini-program button
// with open-type="getPhoneNumber") into the user's phone number.
type PhoneExchanger interface {
	PhoneNumber(appID, secret, code string) (phone string, err error)
}

// accessTokens caches each mini-program's access token. Exchangers are made
// per request, so the cache is shared. Tokens come from stable_token, which
// does not invalidate tokens other server instances hold.
var accessTokens = struct {
	sync.Mutex
	m map[string]cachedToken
}{m: map[string]cachedToken{}}

type cachedToken struct {
	token   string
	expires time.Time
}

func (e *HTTPExchanger) accessToken(appID, secret string, refresh bool) (string, error) {
	key := e.BaseURL + "|" + appID
	accessTokens.Lock()
	defer accessTokens.Unlock()
	if c, ok := accessTokens.m[key]; ok && !refresh && time.Now().Before(c.expires) {
		return c.token, nil
	}
	payload, _ := json.Marshal(map[string]interface{}{
		"grant_type": "client_credential", "appid": appID, "secret": secret, "force_refresh": false,
	})
	resp, err := e.Client.Post(e.BaseURL+"/cgi-bin/stable_token", "application/json", bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("stable_token: %w", err)
	}
	defer resp.Body.Close()
	var body struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
		ErrCode     int    `json:"errcode"`
		ErrMsg      string `json:"errmsg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", fmt.Errorf("stable_token: bad response: %w", err)
	}
	if body.ErrCode != 0 || body.AccessToken == "" {
		return "", fmt.Errorf("stable_token: errcode %d %s", body.ErrCode, body.ErrMsg)
	}
	// Renew five minutes early.
	ttl := time.Duration(body.ExpiresIn)*time.Second - 5*time.Minute
	if ttl < time.Minute {
		ttl = time.Minute
	}
	accessTokens.m[key] = cachedToken{token: body.AccessToken, expires: time.Now().Add(ttl)}
	return body.AccessToken, nil
}

// PhoneNumber calls WeChat's getuserphonenumber. A rejected access token
// (40001 invalid, 42001 expired) is fetched again once.
func (e *HTTPExchanger) PhoneNumber(appID, secret, code string) (string, error) {
	for attempt := 0; attempt < 2; attempt++ {
		token, err := e.accessToken(appID, secret, attempt > 0)
		if err != nil {
			return "", err
		}
		payload, _ := json.Marshal(map[string]string{"code": code})
		resp, err := e.Client.Post(e.BaseURL+"/wxa/business/getuserphonenumber?access_token="+url.QueryEscape(token),
			"application/json", bytes.NewReader(payload))
		if err != nil {
			return "", fmt.Errorf("getuserphonenumber: %w", err)
		}
		var body struct {
			ErrCode   int    `json:"errcode"`
			ErrMsg    string `json:"errmsg"`
			PhoneInfo struct {
				PurePhoneNumber string `json:"purePhoneNumber"`
			} `json:"phone_info"`
		}
		err = json.NewDecoder(resp.Body).Decode(&body)
		resp.Body.Close()
		if err != nil {
			return "", fmt.Errorf("getuserphonenumber: bad response: %w", err)
		}
		if (body.ErrCode == 40001 || body.ErrCode == 42001) && attempt == 0 {
			continue
		}
		if body.ErrCode != 0 || body.PhoneInfo.PurePhoneNumber == "" {
			return "", fmt.Errorf("getuserphonenumber: errcode %d %s", body.ErrCode, body.ErrMsg)
		}
		return body.PhoneInfo.PurePhoneNumber, nil
	}
	return "", fmt.Errorf("getuserphonenumber: access token rejected twice")
}
