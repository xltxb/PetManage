package notification

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"time"

	"pawprint/backend/internal/pkg/wechat"
)

// Ways a wechat_mp notification is delivered (notification_logs.delivered_via).
const (
	ViaOfficialAccount = "mp"  // official-account template message
	ViaMiniProgram     = "wxa" // mini-program subscribe message
)

// maxRetries: a delivery that keeps failing for a temporary reason is
// retried this many times (after 1, 2 and 4 minutes) and then failed.
const maxRetries = 3

var leftover = regexp.MustCompile(`\{[A-Za-z_]+\}`)

// WechatApps gives a tenant's WeChat app credentials and settings.
type WechatApps interface {
	Credentials(tenantID int64, kind string) (appID, secret string, ok bool, err error)
	Extra(tenantID int64, kind string) (map[string]string, error)
}

// WechatSender sends WeChat messages (wechat.Client).
type WechatSender interface {
	SendTemplate(appID, secret string, m wechat.TemplateMessage) error
	SendSubscribe(appID, secret string, m wechat.SubscribeMessage) error
}

// Recipient is how a customer can be reached on WeChat.
type Recipient struct {
	MiniOpenID     string // the mini-program's openid
	FollowerOpenID string // the official account's openid, if they follow it
}

// AppointmentInfo fills appointment notifications.
type AppointmentInfo struct {
	StoreName   string
	PetName     string
	ServiceName string
	Start       *time.Time
}

// DeliveryRepository is what delivery reads and writes, across tenants;
// every call names the row's own tenant.
type DeliveryRepository interface {
	FindDueLogs(channel string, now time.Time, limit int) ([]NotificationLog, error)
	Recipient(tenantID, customerID int64) (Recipient, error)
	AppointmentInfo(tenantID, appointmentID int64) (AppointmentInfo, error)
	// TakeSubscription uses one of the customer's subscribe grants for
	// code; false when none is left.
	TakeSubscription(tenantID, customerID int64, code string) (bool, error)
	ReturnSubscription(tenantID, customerID int64, code string) error
	MarkUnfollowed(tenantID int64, openID string) error
	FinishLog(tenantID, id int64, status, via, errMsg string, at time.Time) error
	RetryLog(tenantID, id int64, retries int16, at time.Time, errMsg string) error
}

// Deliverer sends pending wechat_mp notifications: by the official account
// when the customer follows it and a template is configured, else by a
// mini-program subscribe message when the customer granted one, else the
// notification is skipped (the customer still reads it in the
// mini-program's 消息 page).
type Deliverer struct {
	repo   DeliveryRepository
	apps   WechatApps
	sender WechatSender
	loc    *time.Location
}

func NewDeliverer(repo DeliveryRepository, apps WechatApps, sender WechatSender, loc *time.Location) *Deliverer {
	return &Deliverer{repo: repo, apps: apps, sender: sender, loc: loc}
}

// DeliveryResult counts one run.
type DeliveryResult struct {
	Sent, Skipped, Retried, Failed int
}

// MessagesPage is where a WeChat message opens in the mini-program.
func MessagesPage(logID int64) string {
	return "pages/messages/messages?id=" + strconv.FormatInt(logID, 10)
}

// DeliverDue delivers the wechat_mp notifications that are due.
func (d *Deliverer) DeliverDue(now time.Time, limit int) (DeliveryResult, error) {
	var res DeliveryResult
	logs, err := d.repo.FindDueLogs(ChannelWechatMp, now, limit)
	if err != nil {
		return res, err
	}
	for _, l := range logs {
		via, err := d.deliver(l, now)
		switch {
		case err == nil && via != "":
			res.Sent++
			err = d.repo.FinishLog(l.TenantID, l.ID, StatusSent, via, "", now)
		case err == nil:
			res.Skipped++
			err = d.repo.FinishLog(l.TenantID, l.ID, StatusSkipped, "", "顾客未关注公众号，也没有小程序订阅授权", now)
		case wechat.Permanent(err) || l.RetryCount+1 >= maxRetries:
			res.Failed++
			err = d.repo.FinishLog(l.TenantID, l.ID, StatusFailed, "", clip(err.Error()), now)
		default:
			res.Retried++
			wait := time.Duration(1<<l.RetryCount) * time.Minute
			err = d.repo.RetryLog(l.TenantID, l.ID, l.RetryCount+1, now.Add(wait), clip(err.Error()))
		}
		if err != nil {
			return res, err
		}
	}
	return res, nil
}

// deliver sends one notification; via "" with no error means there is no
// way to reach the customer.
func (d *Deliverer) deliver(l NotificationLog, now time.Time) (string, error) {
	if l.CustomerID == nil {
		return "", nil
	}
	to, err := d.repo.Recipient(l.TenantID, *l.CustomerID)
	if err != nil {
		return "", err
	}
	vars, err := d.vars(l)
	if err != nil {
		return "", err
	}
	page := MessagesPage(l.ID)
	miniAppID, miniSecret, miniOK, err := d.apps.Credentials(l.TenantID, KindWechatMini)
	if err != nil {
		return "", err
	}

	// The official account, if the customer follows it.
	if to.FollowerOpenID != "" {
		mpAppID, mpSecret, ok, err := d.apps.Credentials(l.TenantID, KindWechatMp)
		if err != nil {
			return "", err
		}
		if ok {
			extra, err := d.apps.Extra(l.TenantID, KindWechatMp)
			if err != nil {
				return "", err
			}
			if tpl, ok := TemplateFor(extra, l.TemplateCode); ok {
				m := wechat.TemplateMessage{ToUser: to.FollowerOpenID, TemplateID: tpl.ID, Data: tpl.Render(vars)}
				if miniOK {
					m.MiniAppID, m.MiniPage = miniAppID, page
				}
				err := d.sender.SendTemplate(mpAppID, mpSecret, m)
				var api *wechat.APIError
				switch {
				case err == nil:
					return ViaOfficialAccount, nil
				case errors.As(err, &api) && api.Code == wechat.CodeUnsubscribed:
					// They stopped following: try the mini-program.
					if err := d.repo.MarkUnfollowed(l.TenantID, to.FollowerOpenID); err != nil {
						return "", err
					}
				case !wechat.Permanent(err):
					return "", err
				}
				// A wrong template or field: the mini-program may still work.
			}
		}
	}

	// A mini-program subscribe message, if the customer granted one.
	if !miniOK || to.MiniOpenID == "" {
		return "", nil
	}
	extra, err := d.apps.Extra(l.TenantID, KindWechatMini)
	if err != nil {
		return "", err
	}
	tpl, ok := TemplateFor(extra, l.TemplateCode)
	if !ok {
		return "", nil
	}
	took, err := d.repo.TakeSubscription(l.TenantID, *l.CustomerID, l.TemplateCode)
	if err != nil || !took {
		return "", err
	}
	err = d.sender.SendSubscribe(miniAppID, miniSecret, wechat.SubscribeMessage{
		ToUser: to.MiniOpenID, TemplateID: tpl.ID, Page: page, Data: tpl.Render(vars),
	})
	if err == nil {
		return ViaMiniProgram, nil
	}
	if !wechat.Permanent(err) {
		// Not used after all: keep the grant for the retry.
		if rerr := d.repo.ReturnSubscription(l.TenantID, *l.CustomerID, l.TemplateCode); rerr != nil {
			return "", rerr
		}
	}
	return "", err
}

// vars is the payload, with an appointment's current details filled in.
func (d *Deliverer) vars(l NotificationLog) (map[string]string, error) {
	vars := map[string]string{}
	var payload map[string]interface{}
	if json.Unmarshal([]byte(l.Payload), &payload) == nil {
		for k, v := range payload {
			vars[k] = fmt.Sprint(v)
		}
	}
	if id, err := strconv.ParseInt(vars["appointment_id"], 10, 64); err == nil && id > 0 {
		info, err := d.repo.AppointmentInfo(l.TenantID, id)
		if err != nil {
			return nil, err
		}
		fill := func(k, v string) {
			if v != "" && vars[k] == "" {
				vars[k] = v
			}
		}
		fill("storeName", info.StoreName)
		fill("petName", info.PetName)
		fill("serviceName", info.ServiceName)
		if info.Start != nil {
			fill("time", formatTime(info.Start.In(d.loc)))
		}
	}
	if vars["vaccineName"] == "" {
		vars["vaccineName"] = "疫苗"
	}
	return vars, nil
}

func formatTime(t time.Time) string {
	return fmt.Sprintf("%d月%d日 %s %s", t.Month(), t.Day(), weekdays[t.Weekday()], t.Format("15:04"))
}

func clip(s string) string {
	r := []rune(s)
	if len(r) > 250 {
		return string(r[:250])
	}
	return s
}
