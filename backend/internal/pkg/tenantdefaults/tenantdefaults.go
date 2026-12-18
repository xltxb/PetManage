// Package tenantdefaults holds the data every new tenant and every new store
// starts with, the same as the demo seed data (migrations/000002):
// membership tiers, service categories and tenant settings for a tenant;
// room types and store settings for a store.
//
// The functions write rows protected by row-level security, so tx must be
// limited to the tenant (or bypass it).
package tenantdefaults

import "gorm.io/gorm"

type tierDefault struct {
	code, name         string
	minSpend           int64
	discountRate, sort int
	pointsRate         float64
}

var defaultTiers = []tierDefault{
	{"normal", "普通会员", 0, 100, 0, 1.0},
	{"silver", "银卡会员", 200000, 98, 1, 1.0},
	{"gold", "金卡会员", 800000, 95, 2, 1.5},
	{"diamond", "黑钻会员", 2000000, 90, 3, 2.0},
}

var defaultCategories = []struct{ code, name, color string }{
	{"beauty", "美容", "#E26B41"},
	{"wash", "洗护", "#2A5C4D"},
	{"medical", "医疗", "#5A83A6"},
	{"boarding", "寄养", "#D99A28"},
	{"retail", "零售", "#BC5A78"},
}

var defaultRoomTypes = []struct {
	code, name string
	price      int64
	capacity   int
}{
	{"small", "小型犬舍", 8800, 8},
	{"medium", "中型犬舍", 12800, 6},
	{"large", "大型犬舍", 16800, 4},
	{"cat", "猫舍", 9800, 4},
	{"suite", "豪华套间", 28800, 2},
}

// Tenant-level settings (store_id NULL).
var defaultTenantSettings = [][2]string{
	{"feature.sms_enabled", "false"},
	{"feature.wechat_enabled", "false"},
	{"feature.online_booking_enabled", "true"},
}

// Settings of the first store.
var defaultStoreSettings = [][2]string{
	{"store.business_hours", `{"open":"09:00","close":"21:00"}`},
	{"boarding.checkout_rule", `{"round":"ceil","min_nights":1,"apply_member_discount":false}`},
	{"appointment.cancel_deadline_hours", "2"},
	{"appointment.visit_reminder_hours", "24"},
	{"pet.vaccine_remind_days", "7"},
	{"inventory.allow_negative", "false"},
	{"member.allow_downgrade", "false"},
	{"member.churn_days", "30"},
	{"points.rule", `{"per_yuan":1,"by_tier_rate":true,"recharge_earn":false}`},
}

// InsertTenantDefaults writes a new tenant's membership tiers, service
// categories and tenant-level settings.
func InsertTenantDefaults(tx *gorm.DB, tenantID int64) error {
	for i, t := range defaultTiers {
		if err := tx.Exec(`INSERT INTO membership_tiers (tenant_id, code, name, min_total_spend, discount_rate, points_rate, sort)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, tenantID, t.code, t.name, t.minSpend, t.discountRate, t.pointsRate, i).Error; err != nil {
			return err
		}
	}
	for i, c := range defaultCategories {
		if err := tx.Exec(`INSERT INTO service_categories (tenant_id, code, name, color, sort) VALUES (?, ?, ?, ?, ?)`,
			tenantID, c.code, c.name, c.color, i).Error; err != nil {
			return err
		}
	}
	for _, kv := range defaultTenantSettings {
		if err := tx.Exec(`INSERT INTO system_settings (tenant_id, store_id, key, value) VALUES (?, NULL, ?, ?::jsonb)`,
			tenantID, kv[0], kv[1]).Error; err != nil {
			return err
		}
	}
	return nil
}

// InsertStoreDefaults writes a new store's room types and store settings.
func InsertStoreDefaults(tx *gorm.DB, tenantID, storeID int64) error {
	for i, rt := range defaultRoomTypes {
		if err := tx.Exec(`INSERT INTO room_types (tenant_id, store_id, code, name, price_per_night, capacity, sort)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, tenantID, storeID, rt.code, rt.name, rt.price, rt.capacity, i).Error; err != nil {
			return err
		}
	}
	for _, kv := range defaultStoreSettings {
		if err := tx.Exec(`INSERT INTO system_settings (tenant_id, store_id, key, value) VALUES (?, ?, ?, ?::jsonb)`,
			tenantID, storeID, kv[0], kv[1]).Error; err != nil {
			return err
		}
	}
	return nil
}
