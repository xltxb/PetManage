package wx

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"pawprint/backend/internal/pkg/wechat"
)

// SessionExchanger turns a mini-program login code into the user's openid
// (WeChat's code2Session).
type SessionExchanger interface {
	Exchange(appID, secret, code string) (Session, error)
}

// Session is who a login code belongs to. UnionID is set when the
// mini-program is bound to a WeChat Open Platform account; it is the same
// for the user in the merchant's official account, which is how official
// account followers are matched to customers.
type Session struct {
	OpenID  string
	UnionID string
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

func (e *HTTPExchanger) Exchange(appID, secret, code string) (Session, error) {
	q := url.Values{}
	q.Set("appid", appID)
	q.Set("secret", secret)
	q.Set("js_code", code)
	q.Set("grant_type", "authorization_code")
	resp, err := e.Client.Get(e.BaseURL + "/sns/jscode2session?" + q.Encode())
	if err != nil {
		return Session{}, fmt.Errorf("code2session: %w", err)
	}
	defer resp.Body.Close()
	var body struct {
		OpenID  string `json:"openid"`
		UnionID string `json:"unionid"`
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return Session{}, fmt.Errorf("code2session: bad response: %w", err)
	}
	if body.ErrCode != 0 || body.OpenID == "" {
		return Session{}, fmt.Errorf("code2session: errcode %d %s", body.ErrCode, body.ErrMsg)
	}
	return Session{OpenID: body.OpenID, UnionID: body.UnionID}, nil
}

// PhoneExchanger turns a getPhoneNumber code (from a mini-program button
// with open-type="getPhoneNumber") into the user's phone number.
type PhoneExchanger interface {
	PhoneNumber(appID, secret, code string) (phone string, err error)
}

// PhoneNumber calls WeChat's getuserphonenumber (with an access token from
// stable_token, fetched again once if WeChat rejects the cached one).
func (e *HTTPExchanger) PhoneNumber(appID, secret, code string) (string, error) {
	c := wechat.New(e.BaseURL)
	c.HTTP = e.Client
	return c.PhoneNumber(appID, secret, code)
}
