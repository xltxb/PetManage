package wx

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/errcode"
)

// fakeIntegrations: AppID wxA belongs to tenant 1 (with a secret), wxB to
// tenant 2 (no secret configured).
type fakeIntegrations struct{}

func (fakeIntegrations) TenantByAppID(kind, appID string) (int64, error) {
	switch appID {
	case "wxA":
		return 1, nil
	case "wxB":
		return 2, nil
	}
	return 0, apperr.NotFound("小程序未登记")
}

func (fakeIntegrations) Extra(tenantID int64, kind string) (map[string]string, error) {
	if tenantID == 1 && kind == kindWechatMini {
		return map[string]string{
			"tpl.appointment_confirmed": "TPL-CONF", "data.appointment_confirmed": "thing1={serviceName}",
			"tpl.visit_reminder": "TPL-VISIT", "data.visit_reminder": "thing1={petName};time2={time}",
			"tpl.vaccine_due": "TPL-NODATA", // no fields: not usable
		}, nil
	}
	return map[string]string{}, nil
}

func (fakeIntegrations) Credentials(tenantID int64, kind string) (string, string, bool, error) {
	if tenantID == 1 {
		return "wxA", "secretA", true, nil
	}
	return "", "", false, nil
}

type fakeExchanger struct {
	calls    []string
	openIDs  map[string]string
	unionIDs map[string]string
}

func (f *fakeExchanger) Exchange(appID, secret, code string) (Session, error) {
	f.calls = append(f.calls, appID+"/"+secret+"/"+code)
	if id, ok := f.openIDs[code]; ok {
		return Session{OpenID: id, UnionID: f.unionIDs[code]}, nil
	}
	return Session{}, errors.New("invalid code")
}

func errCode(err error) int {
	var ae *apperr.AppError
	if errors.As(err, &ae) {
		return ae.Code
	}
	return 0
}

// prodService is the service as in production: AppID required, no mock login.
func prodService(repo *fakeRepo, ex *fakeExchanger, appts AppointmentCreator) *Service {
	return NewService(repo, appts, WithTokenSecret(testSecret), WithIntegrations(fakeIntegrations{}), WithSessionExchanger(ex))
}

func TestLoginExchangesCodeWithTenantsOwnAppSecret(t *testing.T) {
	repo := newFakeRepo()
	ex := &fakeExchanger{openIDs: map[string]string{"code-1": "openid-real"}}
	svc := prodService(repo, ex, nil)

	resp, err := svc.Login("wxA", LoginRequest{Code: "code-1", StoreID: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(ex.calls) != 1 || ex.calls[0] != "wxA/secretA/code-1" {
		t.Fatalf("exchange calls = %v", ex.calls)
	}
	if repo.customer.WechatOpenID != "openid-real" || repo.customer.TenantID != 1 {
		t.Fatalf("customer openid %q tenant %d", repo.customer.WechatOpenID, repo.customer.TenantID)
	}
	who, _ := svc.ParseCustomerToken(resp.Token)
	if who.TenantID != 1 {
		t.Fatalf("token tenant = %d", who.TenantID)
	}

	// A code WeChat rejects never logs anyone in, and is not taken as an openid.
	if _, err := svc.Login("wxA", LoginRequest{Code: "openid-real", StoreID: 1}); errCode(err) != errcode.Unauthenticated {
		t.Fatalf("rejected code: %v", err)
	}
}

func TestProductionRefusesMockLoginAndMissingAppID(t *testing.T) {
	svc := prodService(newFakeRepo(), &fakeExchanger{}, nil)
	// Tenant 2 has no AppSecret: in production there is no fallback.
	if _, err := svc.Login("wxB", LoginRequest{Code: "anything", StoreID: 2}); errCode(err) != errcode.BadRequest {
		t.Fatalf("login without configured mini-program: %v", err)
	}
	if _, err := svc.Login("", LoginRequest{Code: "anything", StoreID: 1}); errCode(err) != errcode.BadRequest {
		t.Fatalf("login without AppID: %v", err)
	}
	if _, err := svc.ListServiceOfferings("", 1); errCode(err) != errcode.BadRequest {
		t.Fatalf("offerings without AppID: %v", err)
	}
	if _, err := svc.Login("wx-unknown", LoginRequest{Code: "c", StoreID: 1}); errCode(err) != errcode.NotFound {
		t.Fatalf("unknown AppID: %v", err)
	}
}

func TestAppIDMustOwnTheStore(t *testing.T) {
	ex := &fakeExchanger{openIDs: map[string]string{"c": "o"}}
	appt := &fakeAppointmentCreator{}
	svc := prodService(newFakeRepo(), ex, appt)

	// Store 2 belongs to tenant 2, not to wxA's tenant 1.
	if _, err := svc.Login("wxA", LoginRequest{Code: "c", StoreID: 2}); errCode(err) != errcode.NotFound {
		t.Fatalf("login at another tenant's store: %v", err)
	}
	if _, err := svc.ListServiceOfferings("wxA", 2); errCode(err) != errcode.NotFound {
		t.Fatalf("offerings of another tenant's store: %v", err)
	}
	// A tenant-1 customer using tenant 2's AppID.
	start := time.Date(2031, 6, 3, 2, 0, 0, 0, time.UTC)
	if _, err := svc.CreateAppointment("wxB", me, CreateAppointmentRequest{StoreID: 2, PetID: 2, ServiceOfferingID: 8, ScheduledStart: start}); errCode(err) != errcode.NotFound || appt.req.StoreID != 0 {
		t.Fatalf("booking through another tenant's AppID: %v", err)
	}
	if _, err := svc.CreateAppointment("wxA", me, CreateAppointmentRequest{StoreID: 1, PetID: 2, ServiceOfferingID: 8, ScheduledStart: start}); err != nil {
		t.Fatalf("booking through own AppID: %v", err)
	}
}

func TestHTTPExchanger(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/sns/jscode2session" || q.Get("grant_type") != "authorization_code" {
			http.Error(w, "bad path", 400)
			return
		}
		if q.Get("appid") == "wxA" && q.Get("secret") == "s" && q.Get("js_code") == "good" {
			w.Write([]byte(`{"openid":"oABC","session_key":"k"}`))
			return
		}
		w.Write([]byte(`{"errcode":40029,"errmsg":"invalid code"}`))
	}))
	defer srv.Close()
	ex := NewHTTPExchanger(srv.URL)
	if sess, err := ex.Exchange("wxA", "s", "good"); err != nil || sess.OpenID != "oABC" {
		t.Fatalf("good code: %+v %v", sess, err)
	}
	if _, err := ex.Exchange("wxA", "s", "bad"); err == nil {
		t.Fatal("bad code accepted")
	}
}

func TestTenantBoundBeforeTenantData(t *testing.T) {
	var bound []int64
	repo := newFakeRepo()
	svc := NewService(repo, nil, WithTokenSecret(testSecret), WithIntegrations(fakeIntegrations{}),
		WithSessionExchanger(&fakeExchanger{openIDs: map[string]string{"c": "o"}}),
		WithTenantBinder(func(id int64) error { bound = append(bound, id); return nil }))
	if _, err := svc.Login("wxA", LoginRequest{Code: "c", StoreID: 1}); err != nil {
		t.Fatal(err)
	}
	if len(bound) != 1 || bound[0] != 1 || repo.customer == nil {
		t.Fatalf("bound tenants %v", bound)
	}
	// A store of another tenant is refused before anything is bound.
	bound = nil
	_, _ = svc.Login("wxA", LoginRequest{Code: "c", StoreID: 2})
	if len(bound) != 0 {
		t.Fatalf("bound %v for a refused request", bound)
	}
	failing := NewService(newFakeRepo(), nil, WithTokenSecret(testSecret), WithDevLogin(true),
		WithTenantBinder(func(int64) error { return errors.New("db down") }))
	if _, err := failing.Login("", LoginRequest{Code: "c", StoreID: 1}); errCode(err) != errcode.InternalError {
		t.Fatalf("binder failure: %v", err)
	}
}
