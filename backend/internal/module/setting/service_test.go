package setting

import (
	"errors"
	"testing"

	"gorm.io/gorm"

	"pawprint/backend/internal/pkg/apperr"
)

type fakeSettingRepo struct {
	rows     []SystemSetting
	upserted *SystemSetting
}

// visible mirrors the repo predicate: same tenant, and either the store's row
// or the tenant-level (store_id IS NULL) row.
func (f *fakeSettingRepo) visible(row SystemSetting, tenantID, storeID int64) bool {
	return row.TenantID == tenantID && (row.StoreID == nil || *row.StoreID == storeID)
}

func (f *fakeSettingRepo) GetAll(tenantID, storeID int64) ([]SystemSetting, error) {
	var out []SystemSetting
	for _, row := range f.rows {
		if f.visible(row, tenantID, storeID) {
			out = append(out, row)
		}
	}
	return out, nil
}

func (f *fakeSettingRepo) Get(tenantID, storeID int64, key string) (*SystemSetting, error) {
	for _, row := range f.rows {
		if row.Key == key && f.visible(row, tenantID, storeID) {
			r := row
			return &r, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (f *fakeSettingRepo) Upsert(tenantID int64, s *SystemSetting) error {
	s.TenantID = tenantID
	copy := *s
	f.upserted = &copy
	return nil
}

func TestSetRejectsUnsupportedSettingKey(t *testing.T) {
	repo := &fakeSettingRepo{}
	svc := NewService(repo)

	err := svc.Set(1, 1, "feature.raw_json_escape_hatch", true, 9)

	var appErr *apperr.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("Set error = %v, want AppError", err)
	}
	if repo.upserted != nil {
		t.Fatalf("unsupported key should not be persisted")
	}
}

func TestSetValidatesSettingValueShape(t *testing.T) {
	tests := []struct {
		name  string
		key   string
		value interface{}
	}{
		{name: "boolean flag requires bool", key: "feature.sms_enabled", value: "true"},
		{name: "business hours require open", key: "store.business_hours", value: map[string]interface{}{"close": "21:00"}},
		{name: "business hours require valid time", key: "store.business_hours", value: map[string]interface{}{"open": "24:00", "close": "21:00"}},
		{name: "checkout round enum", key: "boarding.checkout_rule", value: map[string]interface{}{"round": "bankers", "min_nights": float64(1), "apply_member_discount": false}},
		{name: "checkout min nights positive", key: "boarding.checkout_rule", value: map[string]interface{}{"round": "ceil", "min_nights": float64(0), "apply_member_discount": false}},
		{name: "positive integer setting", key: "appointment.cancel_deadline_hours", value: float64(-1)},
		{name: "points rule per yuan non negative", key: "points.rule", value: map[string]interface{}{"per_yuan": float64(-1), "by_tier_rate": true, "recharge_earn": false}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeSettingRepo{}
			svc := NewService(repo)

			err := svc.Set(1, 1, tt.key, tt.value, 9)

			var appErr *apperr.AppError
			if !errors.As(err, &appErr) {
				t.Fatalf("Set error = %v, want AppError", err)
			}
			if repo.upserted != nil {
				t.Fatalf("invalid value should not be persisted")
			}
		})
	}
}

func TestSetPersistsSupportedSetting(t *testing.T) {
	repo := &fakeSettingRepo{}
	svc := NewService(repo)

	err := svc.Set(1, 1, "store.business_hours", map[string]interface{}{"open": "09:00", "close": "21:00"}, 9)
	if err != nil {
		t.Fatalf("Set error = %v", err)
	}
	if repo.upserted == nil {
		t.Fatalf("supported setting was not persisted")
	}
	if repo.upserted.Value != `{"close":"21:00","open":"09:00"}` {
		t.Fatalf("Value = %s", repo.upserted.Value)
	}
	if repo.upserted.TenantID != 1 {
		t.Fatalf("TenantID = %d, want 1", repo.upserted.TenantID)
	}
}

func TestSetTenantLevelSettingCarriesTenant(t *testing.T) {
	repo := &fakeSettingRepo{}
	svc := NewService(repo)

	if err := svc.Set(7, 0, "feature.sms_enabled", true, 9); err != nil {
		t.Fatalf("Set error = %v", err)
	}
	if repo.upserted == nil || repo.upserted.TenantID != 7 || repo.upserted.StoreID != nil {
		t.Fatalf("upserted = %+v, want tenant 7 tenant-level row", repo.upserted)
	}
}

func TestOtherTenantSettingsAreInvisible(t *testing.T) {
	store := int64(3)
	repo := &fakeSettingRepo{rows: []SystemSetting{
		{TenantID: 1, Key: "feature.sms_enabled", Value: "true"},
		{TenantID: 2, Key: "member.churn_days", Value: "30"},
		{TenantID: 2, StoreID: &store, Key: "inventory.allow_negative", Value: "true"},
	}}
	svc := NewService(repo)

	all, err := svc.GetAll(1, 3)
	if err != nil {
		t.Fatalf("GetAll error = %v", err)
	}
	if len(all) != 1 || all["feature.sms_enabled"] != true {
		t.Fatalf("GetAll(tenant 1) = %v, want only tenant 1 rows", all)
	}

	_, err = svc.Get(1, 3, "member.churn_days")
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || appErr.Code != apperr.NotFound("").Code {
		t.Fatalf("Get other tenant's key error = %v, want NotFound", err)
	}
}
