// Package wechat calls the WeChat server APIs that need an access token:
// official-account template messages and followers, mini-program
// subscribe messages and phone numbers. Access tokens come from
// stable_token (which does not invalidate tokens other servers hold) and
// are cached per AppID for the process.
package wechat

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// APIError is an error WeChat answered with.
type APIError struct {
	Code int
	Msg  string
}

func (e *APIError) Error() string { return fmt.Sprintf("wechat errcode %d: %s", e.Code, e.Msg) }

// Error codes the callers act on.
const (
	CodeInvalidToken      = 40001
	CodeTokenExpired      = 42001
	CodeUnsubscribed      = 43004 // the user does not follow the official account
	CodeSubscribeRejected = 43101 // the user has no subscribe-message quota left
)

// Permanent reports whether retrying cannot help: the recipient cannot
// receive the message, or the request itself is wrong.
func Permanent(err error) bool {
	var api *APIError
	if !errors.As(err, &api) {
		return false
	}
	switch api.Code {
	case -1, 45009, 45011: // system busy, API quota, frequency
		return false
	}
	return true
}

// Client talks to one WeChat API server (https://api.weixin.qq.com, or a
// stand-in in tests).
type Client struct {
	BaseURL string
	HTTP    *http.Client
}

func New(baseURL string) *Client {
	return &Client{BaseURL: baseURL, HTTP: &http.Client{Timeout: 8 * time.Second}}
}

var tokens = struct {
	sync.Mutex
	m map[string]cached
}{m: map[string]cached{}}

type cached struct {
	token   string
	expires time.Time
}

// AccessToken returns the app's access token, from the cache unless refresh.
func (c *Client) AccessToken(appID, secret string, refresh bool) (string, error) {
	key := c.BaseURL + "|" + appID
	tokens.Lock()
	defer tokens.Unlock()
	if t, ok := tokens.m[key]; ok && !refresh && time.Now().Before(t.expires) {
		return t.token, nil
	}
	var body struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	err := c.raw(http.MethodPost, "/cgi-bin/stable_token", map[string]interface{}{
		"grant_type": "client_credential", "appid": appID, "secret": secret, "force_refresh": false,
	}, &body)
	if err != nil {
		return "", fmt.Errorf("stable_token: %w", err)
	}
	if body.AccessToken == "" {
		return "", errors.New("stable_token: no access_token")
	}
	// Renew five minutes early.
	ttl := time.Duration(body.ExpiresIn)*time.Second - 5*time.Minute
	if ttl < time.Minute {
		ttl = time.Minute
	}
	tokens.m[key] = cached{token: body.AccessToken, expires: time.Now().Add(ttl)}
	return body.AccessToken, nil
}

// raw sends one request and decodes the answer into out. A non-zero
// errcode becomes an *APIError.
func (c *Client) raw(method, pathAndQuery string, in, out interface{}) error {
	var body *bytes.Reader
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	} else {
		body = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, c.BaseURL+pathAndQuery, body)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(resp.Body); err != nil {
		return err
	}
	var status struct {
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	if err := json.Unmarshal(buf.Bytes(), &status); err != nil {
		return fmt.Errorf("bad response (HTTP %d): %w", resp.StatusCode, err)
	}
	if status.ErrCode != 0 {
		return &APIError{Code: status.ErrCode, Msg: status.ErrMsg}
	}
	if out != nil {
		return json.Unmarshal(buf.Bytes(), out)
	}
	return nil
}

// call sends with the app's access token, fetching a new token once when
// WeChat rejects the cached one.
func (c *Client) call(appID, secret, method, path string, query url.Values, in, out interface{}) error {
	for attempt := 0; ; attempt++ {
		token, err := c.AccessToken(appID, secret, attempt > 0)
		if err != nil {
			return err
		}
		q := url.Values{}
		for k, v := range query {
			q[k] = v
		}
		q.Set("access_token", token)
		err = c.raw(method, path+"?"+q.Encode(), in, out)
		var api *APIError
		if attempt == 0 && errors.As(err, &api) && (api.Code == CodeInvalidToken || api.Code == CodeTokenExpired) {
			continue
		}
		return err
	}
}

// Field is one template data value.
type Field struct {
	Value string `json:"value"`
}

// TemplateMessage is an official-account template message. With
// MiniAppID set, tapping it opens that mini-program page.
type TemplateMessage struct {
	ToUser     string
	TemplateID string
	MiniAppID  string
	MiniPage   string
	Data       map[string]string
}

// SendTemplate sends an official-account template message.
func (c *Client) SendTemplate(appID, secret string, m TemplateMessage) error {
	body := map[string]interface{}{
		"touser": m.ToUser, "template_id": m.TemplateID, "data": fields(m.Data),
	}
	if m.MiniAppID != "" {
		body["miniprogram"] = map[string]string{"appid": m.MiniAppID, "pagepath": m.MiniPage}
	}
	return c.call(appID, secret, http.MethodPost, "/cgi-bin/message/template/send", nil, body, nil)
}

// SubscribeMessage is a mini-program subscribe message.
type SubscribeMessage struct {
	ToUser     string
	TemplateID string
	Page       string
	Data       map[string]string
}

// SendSubscribe sends a mini-program subscribe message; each one uses up
// one of the user's grants for the template.
func (c *Client) SendSubscribe(appID, secret string, m SubscribeMessage) error {
	return c.call(appID, secret, http.MethodPost, "/cgi-bin/message/subscribe/send", nil, map[string]interface{}{
		"touser": m.ToUser, "template_id": m.TemplateID, "page": m.Page, "data": fields(m.Data),
		"miniprogram_state": "formal", "lang": "zh_CN",
	}, nil)
}

func fields(data map[string]string) map[string]Field {
	out := make(map[string]Field, len(data))
	for k, v := range data {
		out[k] = Field{Value: v}
	}
	return out
}

// Followers lists one page (up to 10000) of the official account's
// followers after next ("" from the start). next is "" after the last page.
func (c *Client) Followers(appID, secret, after string) (openIDs []string, next string, err error) {
	var body struct {
		Count int `json:"count"`
		Data  struct {
			OpenID []string `json:"openid"`
		} `json:"data"`
		NextOpenID string `json:"next_openid"`
	}
	q := url.Values{}
	if after != "" {
		q.Set("next_openid", after)
	}
	if err := c.call(appID, secret, http.MethodGet, "/cgi-bin/user/get", q, nil, &body); err != nil {
		return nil, "", err
	}
	if body.Count == 0 || len(body.Data.OpenID) == 0 {
		return nil, "", nil
	}
	return body.Data.OpenID, body.NextOpenID, nil
}

// UserInfo is a follower's subscription state and UnionID.
type UserInfo struct {
	OpenID    string `json:"openid"`
	UnionID   string `json:"unionid"`
	Subscribe int    `json:"subscribe"`
}

// UserInfos looks up to 100 followers at once.
func (c *Client) UserInfos(appID, secret string, openIDs []string) ([]UserInfo, error) {
	list := make([]map[string]string, len(openIDs))
	for i, id := range openIDs {
		list[i] = map[string]string{"openid": id, "lang": "zh_CN"}
	}
	var body struct {
		Users []UserInfo `json:"user_info_list"`
	}
	err := c.call(appID, secret, http.MethodPost, "/cgi-bin/user/info/batchget", nil,
		map[string]interface{}{"user_list": list}, &body)
	return body.Users, err
}

// UserInfoOf looks up one follower.
func (c *Client) UserInfoOf(appID, secret, openID string) (UserInfo, error) {
	var u UserInfo
	err := c.call(appID, secret, http.MethodGet, "/cgi-bin/user/info", url.Values{"openid": {openID}, "lang": {"zh_CN"}}, nil, &u)
	return u, err
}

// PhoneNumber turns a mini-program getPhoneNumber code into the user's
// phone number (without country code).
func (c *Client) PhoneNumber(appID, secret, code string) (string, error) {
	var body struct {
		PhoneInfo struct {
			PurePhoneNumber string `json:"purePhoneNumber"`
		} `json:"phone_info"`
	}
	err := c.call(appID, secret, http.MethodPost, "/wxa/business/getuserphonenumber", nil, map[string]string{"code": code}, &body)
	if err != nil {
		return "", fmt.Errorf("getuserphonenumber: %w", err)
	}
	if body.PhoneInfo.PurePhoneNumber == "" {
		return "", errors.New("getuserphonenumber: no phone")
	}
	return body.PhoneInfo.PurePhoneNumber, nil
}
