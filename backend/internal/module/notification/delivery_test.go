package notification

import (
	"errors"
	"strings"
	"testing"
	"time"

	"pawprint/backend/internal/pkg/wechat"
)

func TestTemplateForAndRender(t *testing.T) {
	extra := map[string]string{
		"tpl.visit_reminder":  " TPL ",
		"data.visit_reminder": "thing1={petName}的{serviceName}\n time2={time} ;phrase3=待到店服务\nbad line\nthing4={unknown}",
	}
	tpl, ok := TemplateFor(extra, "visit_reminder")
	if !ok || tpl.ID != "TPL" || len(tpl.Fields) != 4 {
		t.Fatalf("template: %+v %v", tpl, ok)
	}
	got := tpl.Render(map[string]string{"petName": "豆豆", "serviceName": "一二三四五六七八九十一二三四五六七八", "time": "3月5日 10:00"})
	if got["thing1"] != "豆豆的一二三四五六七八九十一二三四五六…" || got["time2"] != "3月5日 10:00" ||
		got["phrase3"] != "待到店服务" || got["thing4"] != "" {
		t.Fatalf("render: %#v", got)
	}
	if _, ok := TemplateFor(map[string]string{"tpl.vaccine_due": "X"}, "vaccine_due"); ok {
		t.Fatal("a template without fields is not usable")
	}
	if _, ok := TemplateFor(extra, "vaccine_due"); ok {
		t.Fatal("unconfigured code")
	}
}

type fakeDelivery struct {
	logs       []NotificationLog
	to         Recipient
	grants     int
	unfollowed []string
	finished   map[int64]string // id -> status/via/error
	retried    map[int64]string
}

func (f *fakeDelivery) FindDueLogs(channel string, now time.Time, limit int) ([]NotificationLog, error) {
	return f.logs, nil
}
func (f *fakeDelivery) Recipient(tenantID, customerID int64) (Recipient, error) { return f.to, nil }
func (f *fakeDelivery) AppointmentInfo(tenantID, id int64) (AppointmentInfo, error) {
	start := time.Date(2031, 3, 5, 2, 0, 0, 0, time.UTC)
	return AppointmentInfo{StoreName: "旗舰店", PetName: "豆豆", ServiceName: "洗护", Start: &start}, nil
}
func (f *fakeDelivery) TakeSubscription(tenantID, customerID int64, code string) (bool, error) {
	if f.grants == 0 {
		return false, nil
	}
	f.grants--
	return true, nil
}
func (f *fakeDelivery) ReturnSubscription(tenantID, customerID int64, code string) error {
	f.grants++
	return nil
}
func (f *fakeDelivery) MarkUnfollowed(tenantID int64, openID string) error {
	f.unfollowed = append(f.unfollowed, openID)
	return nil
}
func (f *fakeDelivery) FinishLog(tenantID, id int64, status, via, errMsg string, at time.Time) error {
	f.finished[id] = status + "/" + via + "/" + errMsg
	return nil
}
func (f *fakeDelivery) RetryLog(tenantID, id int64, retries int16, at time.Time, errMsg string) error {
	f.retried[id] = errMsg
	return nil
}

type fakeApps struct{ mp, mini bool }

func (a fakeApps) Credentials(tenantID int64, kind string) (string, string, bool, error) {
	if kind == KindWechatMp && a.mp {
		return "wxMP", "mpSecret", true, nil
	}
	if kind == KindWechatMini && a.mini {
		return "wxMINI", "miniSecret", true, nil
	}
	return "", "", false, nil
}
func (a fakeApps) Extra(tenantID int64, kind string) (map[string]string, error) {
	return map[string]string{"tpl.visit_reminder": "TPL-" + kind, "data.visit_reminder": "thing1={petName}\ntime2={time}"}, nil
}

type fakeSender struct {
	templates  []wechat.TemplateMessage
	subscribes []wechat.SubscribeMessage
	mpErr      error
	wxaErr     error
}

func (s *fakeSender) SendTemplate(appID, secret string, m wechat.TemplateMessage) error {
	s.templates = append(s.templates, m)
	return s.mpErr
}
func (s *fakeSender) SendSubscribe(appID, secret string, m wechat.SubscribeMessage) error {
	s.subscribes = append(s.subscribes, m)
	return s.wxaErr
}

func deliveryFixture(to Recipient, grants int, apps fakeApps, sender *fakeSender) (*fakeDelivery, *Deliverer) {
	cid := int64(100)
	repo := &fakeDelivery{
		logs: []NotificationLog{{ID: 7, TenantID: 1, CustomerID: &cid, TemplateCode: "visit_reminder",
			Channel: ChannelWechatMp, Payload: `{"appointment_id":"9"}`}},
		to: to, grants: grants, finished: map[int64]string{}, retried: map[int64]string{},
	}
	return repo, NewDeliverer(repo, apps, sender, time.FixedZone("CST", 8*3600))
}

func TestDeliverByOfficialAccount(t *testing.T) {
	sender := &fakeSender{}
	repo, d := deliveryFixture(Recipient{MiniOpenID: "oMini", FollowerOpenID: "oMP"}, 1, fakeApps{mp: true, mini: true}, sender)
	res, err := d.DeliverDue(time.Now(), 10)
	if err != nil || res.Sent != 1 || repo.finished[7] != "sent/mp/" {
		t.Fatalf("res %+v err %v finished %v", res, err, repo.finished)
	}
	m := sender.templates[0]
	if m.ToUser != "oMP" || m.TemplateID != "TPL-wechat_mp" || m.MiniAppID != "wxMINI" ||
		m.MiniPage != "pages/messages/messages?id=7" || m.Data["thing1"] != "豆豆" || m.Data["time2"] != "3月5日 周三 10:00" {
		t.Fatalf("template message %+v", m)
	}
	if repo.grants != 1 || len(sender.subscribes) != 0 {
		t.Fatal("a subscribe grant was used although the official account delivered")
	}
}

func TestDeliverFallsBackToSubscribeMessage(t *testing.T) {
	// Unfollowed since the last sync: WeChat says 43004.
	sender := &fakeSender{mpErr: &wechat.APIError{Code: wechat.CodeUnsubscribed}}
	repo, d := deliveryFixture(Recipient{MiniOpenID: "oMini", FollowerOpenID: "oMP"}, 1, fakeApps{mp: true, mini: true}, sender)
	if _, err := d.DeliverDue(time.Now(), 10); err != nil {
		t.Fatal(err)
	}
	if repo.finished[7] != "sent/wxa/" || strings.Join(repo.unfollowed, ",") != "oMP" || repo.grants != 0 {
		t.Fatalf("finished %v unfollowed %v grants %d", repo.finished, repo.unfollowed, repo.grants)
	}
	s := sender.subscribes[0]
	if s.ToUser != "oMini" || s.TemplateID != "TPL-wechat_mini" || s.Page != "pages/messages/messages?id=7" {
		t.Fatalf("subscribe message %+v", s)
	}
}

func TestDeliverWithoutAnyWayIsSkipped(t *testing.T) {
	for name, c := range map[string]struct {
		to     Recipient
		grants int
		apps   fakeApps
	}{
		"no follow, no grant":        {Recipient{MiniOpenID: "oMini"}, 0, fakeApps{mp: true, mini: true}},
		"follows, but no mp account": {Recipient{FollowerOpenID: "oMP"}, 0, fakeApps{mini: true}},
		"grant, but no mini-program": {Recipient{MiniOpenID: "oMini"}, 1, fakeApps{mp: true}},
		"grant, but no mini openid":  {Recipient{}, 1, fakeApps{mini: true}},
	} {
		sender := &fakeSender{}
		repo, d := deliveryFixture(c.to, c.grants, c.apps, sender)
		if res, err := d.DeliverDue(time.Now(), 10); err != nil || res.Skipped != 1 || !strings.HasPrefix(repo.finished[7], "skipped//") {
			t.Errorf("%s: res %+v err %v finished %v", name, res, err, repo.finished)
		}
		if repo.grants != c.grants {
			t.Errorf("%s: grants %d, want %d", name, repo.grants, c.grants)
		}
	}
}

func TestDeliverRetriesTemporaryFailures(t *testing.T) {
	busy := &wechat.APIError{Code: -1, Msg: "system busy"}

	// Subscribe message busy: the grant is kept for the retry.
	sender := &fakeSender{wxaErr: busy}
	repo, d := deliveryFixture(Recipient{MiniOpenID: "oMini"}, 1, fakeApps{mini: true}, sender)
	if res, _ := d.DeliverDue(time.Now(), 10); res.Retried != 1 || repo.grants != 1 || !strings.Contains(repo.retried[7], "system busy") {
		t.Fatalf("retry: %+v grants %d retried %v", res, repo.grants, repo.retried)
	}

	// The last attempt fails for good.
	repo.logs[0].RetryCount = maxRetries - 1
	repo.retried = map[int64]string{}
	if res, _ := d.DeliverDue(time.Now(), 10); res.Failed != 1 || !strings.HasPrefix(repo.finished[7], "failed//") {
		t.Fatalf("last attempt: %+v %v", res, repo.finished)
	}

	// A network error on the official account is retried too.
	sender = &fakeSender{mpErr: errors.New("connection reset")}
	repo, d = deliveryFixture(Recipient{FollowerOpenID: "oMP"}, 0, fakeApps{mp: true}, sender)
	if res, _ := d.DeliverDue(time.Now(), 10); res.Retried != 1 {
		t.Fatalf("network error: %+v", res)
	}

	// WeChat refusing the subscribe message (no quota there) fails at once.
	sender = &fakeSender{wxaErr: &wechat.APIError{Code: wechat.CodeSubscribeRejected}}
	repo, d = deliveryFixture(Recipient{MiniOpenID: "oMini"}, 1, fakeApps{mini: true}, sender)
	if res, _ := d.DeliverDue(time.Now(), 10); res.Failed != 1 || repo.grants != 0 {
		t.Fatalf("rejected: %+v grants %d", res, repo.grants)
	}
}
