// Package wechatmp keeps each tenant's official-account followers: the
// account's server callback records follow and unfollow events, and a
// periodic sync records the followers there already are. Followers carry
// the UnionID that matches them to customers (see migration 000009).
package wechatmp

import (
	"crypto/sha1"
	"crypto/subtle"
	"encoding/hex"
	"encoding/xml"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"

	"pawprint/backend/internal/pkg/wechat"
)

const kindWechatMp = "wechat_mp"

// TokenKey names the server token in the wechat_mp integration's extra
// settings: the "令牌(Token)" set in the official account's server
// configuration.
const TokenKey = "server_token"

// Apps gives a tenant's official-account credentials and settings.
type Apps interface {
	Credentials(tenantID int64, kind string) (appID, secret string, ok bool, err error)
	Extra(tenantID int64, kind string) (map[string]string, error)
}

// Client is the part of wechat.Client this package uses.
type Client interface {
	Followers(appID, secret, after string) ([]string, string, error)
	UserInfos(appID, secret string, openIDs []string) ([]wechat.UserInfo, error)
	UserInfoOf(appID, secret, openID string) (wechat.UserInfo, error)
}

// Repo stores followers; every call names the tenant.
type Repo struct{ db *gorm.DB }

func NewRepo(db *gorm.DB) *Repo { return &Repo{db: db} }

// Follow records a follower (its UnionID kept when the new one is empty).
func (r *Repo) Follow(tenantID int64, openID, unionID string) error {
	return r.db.Exec(`INSERT INTO wechat_mp_followers (tenant_id, openid, unionid, subscribed, updated_at)
		VALUES (?, ?, NULLIF(?, ''), true, now())
		ON CONFLICT (tenant_id, openid) DO UPDATE SET subscribed = true, updated_at = now(),
			unionid = COALESCE(EXCLUDED.unionid, wechat_mp_followers.unionid)`, tenantID, openID, unionID).Error
}

func (r *Repo) Unfollow(tenantID int64, openID string) error {
	return r.db.Exec(`UPDATE wechat_mp_followers SET subscribed = false, updated_at = now()
		WHERE tenant_id = ? AND openid = ?`, tenantID, openID).Error
}

// UnfollowNotSeenSince marks followers the sync did not list as gone.
func (r *Repo) UnfollowNotSeenSince(tenantID int64, since time.Time) error {
	return r.db.Exec(`UPDATE wechat_mp_followers SET subscribed = false, updated_at = now()
		WHERE tenant_id = ? AND subscribed AND updated_at < ?`, tenantID, since).Error
}

// TenantsWithAccount lists the tenants that configured an official account.
func TenantsWithAccount(db *gorm.DB) ([]int64, error) {
	var ids []int64
	err := db.Raw(`SELECT ti.tenant_id FROM tenant_integrations ti
		JOIN tenants t ON t.id = ti.tenant_id AND t.status = 1 AND t.deleted_at IS NULL
		WHERE ti.kind = ? AND COALESCE(ti.app_id, '') <> '' AND ti.secret_enc IS NOT NULL
		ORDER BY ti.tenant_id`, kindWechatMp).Scan(&ids).Error
	return ids, err
}

// ValidSignature checks a server-callback request: WeChat signs it with
// SHA-1 over the sorted token, timestamp and nonce.
func ValidSignature(token, signature, timestamp, nonce string) bool {
	if token == "" || signature == "" {
		return false
	}
	parts := []string{token, timestamp, nonce}
	sort.Strings(parts)
	sum := sha1.Sum([]byte(strings.Join(parts, "")))
	want := hex.EncodeToString(sum[:])
	return subtle.ConstantTimeCompare([]byte(want), []byte(strings.ToLower(signature))) == 1
}

// Event is the part of a callback message this package reads (plaintext
// or compatible mode; a safe-mode message has only Encrypt and is ignored).
type Event struct {
	FromUserName string `xml:"FromUserName"`
	MsgType      string `xml:"MsgType"`
	Event        string `xml:"Event"`
	Encrypt      string `xml:"Encrypt"`
}

func ParseEvent(body []byte) (Event, error) {
	var e Event
	err := xml.Unmarshal(body, &e)
	return e, err
}

// HandleEvent records a follow or unfollow. A follow looks the follower's
// UnionID up; if that fails it is recorded without one and the next sync
// fills it in.
func HandleEvent(repo *Repo, apps Apps, client Client, tenantID int64, e Event) error {
	if e.MsgType != "event" || e.FromUserName == "" {
		return nil
	}
	switch strings.ToLower(e.Event) {
	case "subscribe":
		unionID := ""
		if appID, secret, ok, err := apps.Credentials(tenantID, kindWechatMp); err == nil && ok {
			if u, err := client.UserInfoOf(appID, secret, e.FromUserName); err == nil {
				unionID = u.UnionID
			}
		}
		return repo.Follow(tenantID, e.FromUserName, unionID)
	case "unsubscribe":
		return repo.Unfollow(tenantID, e.FromUserName)
	}
	return nil
}

// Sync records every current follower of the tenant's official account
// with its UnionID, and marks those no longer listed as gone. It returns
// how many followers it saw.
func Sync(repo *Repo, apps Apps, client Client, tenantID int64, now time.Time) (int, error) {
	appID, secret, ok, err := apps.Credentials(tenantID, kindWechatMp)
	if err != nil || !ok {
		return 0, err
	}
	seen := 0
	after := ""
	for {
		openIDs, next, err := client.Followers(appID, secret, after)
		if err != nil {
			return seen, err
		}
		for i := 0; i < len(openIDs); i += 100 {
			end := i + 100
			if end > len(openIDs) {
				end = len(openIDs)
			}
			infos, err := client.UserInfos(appID, secret, openIDs[i:end])
			if err != nil {
				return seen, err
			}
			for _, u := range infos {
				if u.Subscribe == 0 {
					if err := repo.Unfollow(tenantID, u.OpenID); err != nil {
						return seen, err
					}
					continue
				}
				if err := repo.Follow(tenantID, u.OpenID, u.UnionID); err != nil {
					return seen, err
				}
				seen++
			}
		}
		if next == "" || len(openIDs) == 0 {
			break
		}
		after = next
	}
	return seen, repo.UnfollowNotSeenSince(tenantID, now)
}
