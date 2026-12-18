package integration

import (
	"bytes"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"gorm.io/gorm"

	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/errcode"
	"pawprint/backend/internal/pkg/secretbox"
)

type fakeRepo struct {
	rows    map[[2]string]*Integration // {tenant, kind}
	tenants map[string]int64
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{rows: map[[2]string]*Integration{}, tenants: map[string]int64{"default": 1, "t2": 2}}
}

func key(t int64, kind string) [2]string { return [2]string{string(rune('0' + t)), kind} }

func (f *fakeRepo) List(tenantID int64) ([]Integration, error) {
	var out []Integration
	for _, r := range f.rows {
		if r.TenantID == tenantID {
			out = append(out, *r)
		}
	}
	return out, nil
}

func (f *fakeRepo) Get(tenantID int64, kind string) (*Integration, error) {
	r, ok := f.rows[key(tenantID, kind)]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	c := *r
	return &c, nil
}

func (f *fakeRepo) Upsert(i *Integration) error {
	for k, r := range f.rows {
		if k != key(i.TenantID, i.Kind) && r.Kind == i.Kind && r.Kind == KindWechatMini && r.AppID != nil && i.AppID != nil && *r.AppID == *i.AppID {
			return errors.New(`duplicate key value violates unique constraint "uq_tenant_integrations_app"`)
		}
	}
	c := *i
	f.rows[key(i.TenantID, i.Kind)] = &c
	return nil
}

func (f *fakeRepo) FindTenantByAppID(kind, appID string) (int64, error) {
	for _, r := range f.rows {
		if r.Kind == kind && r.AppID != nil && *r.AppID == appID {
			return r.TenantID, nil
		}
	}
	return 0, gorm.ErrRecordNotFound
}

func (f *fakeRepo) FindTenantIDByCode(code string) (int64, error) {
	id, ok := f.tenants[code]
	if !ok {
		return 0, gorm.ErrRecordNotFound
	}
	return id, nil
}

func newTestService(t *testing.T) (*Service, *fakeRepo) {
	t.Helper()
	box, err := secretbox.New(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{3}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	repo := newFakeRepo()
	return NewService(repo, box), repo
}

func codeOf(err error) int {
	var ae *apperr.AppError
	if errors.As(err, &ae) {
		return ae.Code
	}
	return 0
}

func TestSaveEncryptsAndNeverShowsSecret(t *testing.T) {
	svc, repo := newTestService(t)
	view, err := svc.Save(1, KindWechatMini, SaveRequest{AppID: " wx123 ", Secret: "app-secret", Extra: map[string]string{"note": "a"}})
	if err != nil {
		t.Fatal(err)
	}
	if view.AppID != "wx123" || !view.SecretSet || view.Extra["note"] != "a" {
		t.Fatalf("view = %+v", view)
	}
	stored := repo.rows[key(1, KindWechatMini)]
	if bytes.Contains(stored.SecretEnc, []byte("app-secret")) {
		t.Fatal("secret stored in plaintext")
	}
	appID, secret, ok, err := svc.Credentials(1, KindWechatMini)
	if err != nil || !ok || appID != "wx123" || secret != "app-secret" {
		t.Fatalf("Credentials = %q %q %v %v", appID, secret, ok, err)
	}

	// Saving without a secret keeps the stored one.
	if _, err := svc.Save(1, KindWechatMini, SaveRequest{AppID: "wx123"}); err != nil {
		t.Fatal(err)
	}
	if _, secret, _, _ := svc.Credentials(1, KindWechatMini); secret != "app-secret" {
		t.Fatalf("secret after saving without one = %q", secret)
	}

	views, _ := svc.List(1)
	if len(views) != 3 {
		t.Fatalf("list has %d kinds, want 3", len(views))
	}
	for _, v := range views {
		if strings.Contains(strings.Join([]string{v.AppID, v.Kind}, ""), "app-secret") {
			t.Fatal("list shows the secret")
		}
	}
}

func TestSaveValidates(t *testing.T) {
	svc, _ := newTestService(t)
	if _, err := svc.Save(1, "email", SaveRequest{AppID: "x"}); codeOf(err) != errcode.NotFound {
		t.Fatalf("unknown kind: %v", err)
	}
	if _, err := svc.Save(1, KindSMS, SaveRequest{AppID: "  "}); codeOf(err) != errcode.BadRequest {
		t.Fatalf("empty app id: %v", err)
	}
	noKey := NewService(newFakeRepo(), &secretbox.Box{})
	if _, err := noKey.Save(1, KindSMS, SaveRequest{AppID: "k", Secret: "s"}); codeOf(err) != errcode.BadRequest {
		t.Fatalf("secret without master key: %v", err)
	}
}

func TestAppIDBelongsToOneTenant(t *testing.T) {
	svc, _ := newTestService(t)
	if _, err := svc.Save(1, KindWechatMini, SaveRequest{AppID: "wxA", Secret: "s"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Save(2, KindWechatMini, SaveRequest{AppID: "wxA", Secret: "s"}); codeOf(err) != errcode.ResourceConflict {
		t.Fatalf("second tenant taking the same AppID: %v", err)
	}
	if id, err := svc.TenantByAppID(KindWechatMini, "wxA"); err != nil || id != 1 {
		t.Fatalf("TenantByAppID = %d, %v", id, err)
	}
	if _, err := svc.TenantByAppID(KindWechatMini, "unknown"); codeOf(err) != errcode.NotFound {
		t.Fatalf("unknown AppID: %v", err)
	}
}

func TestTenantsDoNotSeeEachOther(t *testing.T) {
	svc, _ := newTestService(t)
	_, _ = svc.Save(1, KindSMS, SaveRequest{AppID: "key-1", Secret: "s1"})
	views, _ := svc.List(2)
	for _, v := range views {
		if v.AppID != "" || v.SecretSet {
			t.Fatalf("tenant 2 sees %+v", v)
		}
	}
	if svc.Configured(2, KindSMS) || !svc.Configured(1, KindSMS) {
		t.Fatal("Configured mixes tenants")
	}
	if _, _, ok, _ := svc.Credentials(2, KindSMS); ok {
		t.Fatal("tenant 2 got tenant 1's credentials")
	}
}

func TestImportFromEnvOnce(t *testing.T) {
	svc, _ := newTestService(t)
	creds := []EnvCredentials{
		{Kind: KindWechatMini, AppID: "wxEnv", Secret: "envsecret"},
		{Kind: KindSMS, AppID: "", Secret: "ignored"}, // incomplete: skipped
	}
	done, err := svc.ImportFromEnv("default", creds)
	if err != nil || len(done) != 1 || done[0] != KindWechatMini {
		t.Fatalf("first import = %v, %v", done, err)
	}
	// Already configured in the database: the environment no longer wins.
	_, _ = svc.Save(1, KindWechatMini, SaveRequest{AppID: "wxEnv", Secret: "changed-in-ui"})
	done, _ = svc.ImportFromEnv("default", creds)
	if len(done) != 0 {
		t.Fatalf("second import = %v, want nothing", done)
	}
	if _, secret, _, _ := svc.Credentials(1, KindWechatMini); secret != "changed-in-ui" {
		t.Fatalf("secret = %q, want the one saved in the UI", secret)
	}

	noKey := NewService(newFakeRepo(), &secretbox.Box{})
	if _, err := noKey.ImportFromEnv("default", creds); err == nil {
		t.Fatal("import without a master key should report an error")
	}
}

func TestTenantsMayShareSMSAndOfficialAccount(t *testing.T) {
	svc, _ := newTestService(t)
	for _, kind := range []string{KindSMS, KindWechatMp} {
		if _, err := svc.Save(1, kind, SaveRequest{AppID: "shared", Secret: "s"}); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Save(2, kind, SaveRequest{AppID: "shared", Secret: "s"}); err != nil {
			t.Fatalf("%s shared by two tenants: %v", kind, err)
		}
	}
}
