package wx

import "testing"

func TestLoginRecordsTheUnionID(t *testing.T) {
	repo := newFakeRepo()
	ex := &fakeExchanger{
		openIDs:  map[string]string{"c1": "o-1", "c2": "o-1", "c3": "o-1"},
		unionIDs: map[string]string{"c1": "", "c2": "u-1"},
	}
	svc := prodService(repo, ex, nil)
	if _, err := svc.Login("wxA", LoginRequest{Code: "c1", StoreID: 1}); err != nil {
		t.Fatal(err)
	}
	if repo.customer.WechatUnionID != "" {
		t.Fatalf("unionid without one from WeChat: %q", repo.customer.WechatUnionID)
	}
	// Bound to the Open Platform later: the next login records it.
	if _, err := svc.Login("wxA", LoginRequest{Code: "c2", StoreID: 1}); err != nil {
		t.Fatal(err)
	}
	if repo.customer.WechatUnionID != "u-1" || len(repo.customers) != 1 {
		t.Fatalf("unionid %q, customers %d", repo.customer.WechatUnionID, len(repo.customers))
	}
	// A login without one keeps it.
	if _, err := svc.Login("wxA", LoginRequest{Code: "c3", StoreID: 1}); err != nil || repo.customer.WechatUnionID != "u-1" {
		t.Fatalf("kept unionid: %q %v", repo.customer.WechatUnionID, err)
	}
}

func TestSubscribeRecordsOnlyTheMerchantsTemplates(t *testing.T) {
	repo := newFakeRepo()
	svc := prodService(repo, &fakeExchanger{}, nil)

	got, err := svc.SubscribeTemplates("wxA", 1)
	// vaccine_due has a template ID but no fields: not offered.
	if err != nil || len(got) != 2 || got["appointment_confirmed"] != "TPL-CONF" || got["visit_reminder"] != "TPL-VISIT" {
		t.Fatalf("templates: %v %v", got, err)
	}
	n, err := svc.Subscribe("wxA", me, SubscribeRequest{StoreID: 1, Accepted: []string{"TPL-VISIT", "SOMEONE-ELSES", "TPL-NODATA"}})
	if err != nil || n != 1 || repo.grants["1/1/visit_reminder"] != 1 || len(repo.grants) != 1 {
		t.Fatalf("subscribe: %d %v grants %v", n, err, repo.grants)
	}
	if _, err := svc.Subscribe("wxB", me, SubscribeRequest{StoreID: 1, Accepted: []string{"TPL-VISIT"}}); err == nil {
		t.Fatal("another tenant's mini-program recorded a grant")
	}
}
