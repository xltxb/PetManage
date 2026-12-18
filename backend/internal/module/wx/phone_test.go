package wx

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"pawprint/backend/internal/module/member"
	"pawprint/backend/internal/pkg/errcode"
)

// phoneExchanger answers getPhoneNumber codes "p:<phone>".
type phoneExchanger struct{ fakeExchanger }

func (p *phoneExchanger) PhoneNumber(appID, secret, code string) (string, error) {
	if appID != "wxA" || secret != "secretA" || !strings.HasPrefix(code, "p:") {
		return "", errors.New("bad code")
	}
	return strings.TrimPrefix(code, "p:"), nil
}

func bindSetup() (*fakeRepo, *Service) {
	repo := newFakeRepo()
	repo.strict = true
	repo.customers = []*member.Customer{
		{ID: 1, TenantID: 1, Phone: "wxo-me", WechatOpenID: "o-me"},
		{ID: 2, TenantID: 1, Phone: "13800000002"},                          // in-store member
		{ID: 3, TenantID: 1, Phone: "13800000003", WechatOpenID: "o-other"}, // bound to another WeChat user
		{ID: 4, TenantID: 2, Phone: "13800000004"},                          // another tenant's member
	}
	svc := NewService(repo, nil, WithIntegrations(fakeIntegrations{}), WithSessionExchanger(&phoneExchanger{}),
		WithTokenSecret("test-secret"))
	return repo, svc
}

func TestBindPhoneWithoutMemberSetsThePhone(t *testing.T) {
	repo, svc := bindSetup()
	got, err := svc.BindPhone("wxA", me, BindPhoneRequest{StoreID: 1, Code: "p:13900001111"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Merged || got.CustomerID != 1 || got.Phone != "139****1111" || repo.customers[0].Phone != "13900001111" {
		t.Fatalf("bind: %+v, phone now %q", got, repo.customers[0].Phone)
	}
	who, err := svc.ParseCustomerToken(got.Token)
	if err != nil || who != me {
		t.Fatalf("token: %+v %v", who, err)
	}
	// A second bind is refused.
	if _, err := svc.BindPhone("wxA", me, BindPhoneRequest{StoreID: 1, Code: "p:13900002222"}); errCode(err) != errcode.BadRequest {
		t.Fatalf("second bind: %v", err)
	}
}

func TestBindPhoneMergesIntoTheInStoreMember(t *testing.T) {
	repo, svc := bindSetup()
	got, err := svc.BindPhone("wxA", me, BindPhoneRequest{StoreID: 1, Code: "p:13800000002"})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Merged || got.CustomerID != 2 || fmt.Sprint(repo.merged) != "[[1 2]]" {
		t.Fatalf("merge: %+v %v", got, repo.merged)
	}
	who, _ := svc.ParseCustomerToken(got.Token)
	if who.CustomerID != 2 || who.TenantID != 1 {
		t.Fatalf("token after merge names %+v", who)
	}
	// The old token now fails, so the mini-program logs in again.
	if _, err := svc.Me("wxA", me); errCode(err) != errcode.Unauthenticated {
		t.Fatalf("old token after merge: %v", err)
	}
	if card, err := svc.Me("wxA", who); err != nil || card == nil {
		t.Fatalf("member's card: %v", err)
	}
}

func TestBindPhoneRefusals(t *testing.T) {
	for _, c := range []struct {
		name  string
		appID string
		code  string
		want  int
	}{
		{"member bound to another WeChat user", "wxA", "p:13800000003", errcode.ResourceConflict},
		{"WeChat rejects the code", "wxA", "nonsense", errcode.BadRequest},
		{"not a phone", "wxA", "p:12ab", errcode.BadRequest},
		{"another tenant's mini-program", "wxB", "p:13800000004", errcode.NotFound},
	} {
		repo, svc := bindSetup()
		if _, err := svc.BindPhone(c.appID, me, BindPhoneRequest{StoreID: 1, Code: c.code}); errCode(err) != c.want {
			t.Errorf("%s: %v, want code %d", c.name, err, c.want)
		}
		if len(repo.merged) != 0 || repo.customers[0].Phone != "wxo-me" {
			t.Errorf("%s: changed something: merged %v phone %q", c.name, repo.merged, repo.customers[0].Phone)
		}
	}

	// Another tenant's member with the same phone is never merged: in tenant
	// 1 that phone is simply free.
	repo, svc := bindSetup()
	if got, err := svc.BindPhone("wxA", me, BindPhoneRequest{StoreID: 1, Code: "p:13800000004"}); err != nil || got.Merged {
		t.Fatalf("phone of another tenant's member: %+v %v", got, err)
	}
	if repo.customers[3].Phone != "13800000004" || len(repo.merged) != 0 {
		t.Fatal("touched another tenant's member")
	}

	// Lost race: someone took the phone between the lookup and the update.
	repo, svc = bindSetup()
	repo.phoneTaken = true
	if _, err := svc.BindPhone("wxA", me, BindPhoneRequest{StoreID: 1, Code: "p:13900001111"}); errCode(err) != errcode.ResourceConflict {
		t.Fatalf("phone taken meanwhile: %v", err)
	}
}

func TestBindPhoneInDevelopmentTakesTheCodeAsThePhone(t *testing.T) {
	repo := newFakeRepo()
	repo.strict = true
	repo.customers = []*member.Customer{{ID: 1, TenantID: 2, Phone: "wxo-dev", WechatOpenID: "o-dev"}}
	dev := newDevService(repo, nil, WithTokenSecret("test-secret"))
	who := CustomerIdentity{TenantID: 2, CustomerID: 1}
	got, err := dev.BindPhone("", who, BindPhoneRequest{StoreID: 2, Code: "13700001234"})
	if err != nil || got.Merged || repo.customers[0].Phone != "13700001234" {
		t.Fatalf("dev bind: %+v %v", got, err)
	}
}

// TestHTTPPhoneNumber talks to a stand-in for WeChat: the access token is
// fetched once and reused, and fetched again when WeChat rejects it.
func TestHTTPPhoneNumber(t *testing.T) {
	tokens, phoneCalls := 0, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cgi-bin/stable_token":
			var body map[string]interface{}
			json.NewDecoder(r.Body).Decode(&body)
			if body["appid"] != "wxPHONE" || body["secret"] != "s" || body["grant_type"] != "client_credential" {
				w.Write([]byte(`{"errcode":40013,"errmsg":"invalid appid"}`))
				return
			}
			tokens++
			fmt.Fprintf(w, `{"access_token":"T%d","expires_in":7200}`, tokens)
		case "/wxa/business/getuserphonenumber":
			phoneCalls++
			var body map[string]string
			json.NewDecoder(r.Body).Decode(&body)
			tok := r.URL.Query().Get("access_token")
			switch {
			case tok == "T1" && phoneCalls == 2:
				w.Write([]byte(`{"errcode":40001,"errmsg":"invalid credential"}`))
			case tok != "T1" && tok != "T2":
				w.Write([]byte(`{"errcode":40001,"errmsg":"invalid credential"}`))
			case body["code"] == "good":
				w.Write([]byte(`{"errcode":0,"errmsg":"ok","phone_info":{"phoneNumber":"+86 13912345678","purePhoneNumber":"13912345678","countryCode":"86"}}`))
			default:
				w.Write([]byte(`{"errcode":40029,"errmsg":"invalid code"}`))
			}
		}
	}))
	defer srv.Close()
	e := NewHTTPExchanger(srv.URL)

	if phone, err := e.PhoneNumber("wxPHONE", "s", "good"); err != nil || phone != "13912345678" {
		t.Fatalf("first: %q %v", phone, err)
	}
	// The second call reuses T1, WeChat rejects it, a new token is fetched.
	if phone, err := NewHTTPExchanger(srv.URL).PhoneNumber("wxPHONE", "s", "good"); err != nil || phone != "13912345678" {
		t.Fatalf("after token rejected: %q %v", phone, err)
	}
	if tokens != 2 || phoneCalls != 3 {
		t.Fatalf("tokens fetched %d, phone calls %d; want 2 and 3", tokens, phoneCalls)
	}
	if _, err := e.PhoneNumber("wxPHONE", "s", "bad"); err == nil {
		t.Fatal("bad code accepted")
	}
	if _, err := e.PhoneNumber("wxOTHER", "s", "good"); err == nil {
		t.Fatal("bad AppID accepted")
	}
}

func TestPlaceholderPhonesDoNotRepeat(t *testing.T) {
	// Two openids that share their first 18 characters.
	a, b := wxPhone("oAbCdEfGhIjKlMnOpQ-first"), wxPhone("oAbCdEfGhIjKlMnOpQ-second")
	if a == b || len(a) != 20 || len(b) != 20 || hasRealPhone(a) {
		t.Fatalf("placeholders %q %q", a, b)
	}
	if wxPhone("same") != wxPhone("same") {
		t.Fatal("placeholder is not stable")
	}
}
