package wx

import (
	"fmt"
	"testing"
	"time"

	"pawprint/backend/internal/pkg/errcode"
)

func TestRenderMessage(t *testing.T) {
	start := time.Date(2031, 3, 5, 2, 0, 0, 0, time.UTC) // 10:00 in Beijing, a Wednesday
	id := int64(9)
	got := renderMessage(messageRow{
		ID: 1, TemplateCode: "appointment_confirmed",
		Payload: `{"appointment_id":"9","start_at":"2031-03-05T02:00:00Z"}`,
		Title:   "预约成功", Content: "您在{storeName}的预约已确认：{serviceName} {time}",
		AppointmentID: &id, ScheduledStart: &start, StoreName: "旗舰店", PetName: "豆豆", ServiceName: "洗护、修剪",
	})
	if got.Content != "您在旗舰店的预约已确认：洗护、修剪 3月5日 周三 10:00" || got.Link != "/pages/my/my" || got.Read {
		t.Fatalf("appointment message: %+v", got)
	}

	// A merchant template, a missing field, no appointment: nothing shows as "{name}".
	got = renderMessage(messageRow{
		ID: 2, TemplateCode: "vaccine_due", Payload: `{"petName":"可乐","dueAt":"2031-04-01"}`,
		Content: "【爪迹】{petName}的{vaccineName}将于{dueDate}到期 {unknownField}",
	})
	if got.Title != "疫苗到期提醒" || got.Content != "【爪迹】可乐的疫苗将于2031-04-01到期" || got.Link != "" {
		t.Fatalf("vaccine message: %+v", got)
	}

	// No template at all: the built-in wording.
	got = renderMessage(messageRow{ID: 3, TemplateCode: "visit_reminder", Payload: `not json`, PetName: "豆豆"})
	if got.Title != "到店提醒" || got.Content != "豆豆的预约将于开始，请准时到店。" {
		t.Fatalf("built-in: %+v", got)
	}
}

func TestMessagesForTheCustomer(t *testing.T) {
	repo := newFakeRepo()
	now := time.Now()
	repo.messages = []messageRow{
		{ID: 1, TemplateCode: "appointment_confirmed", Payload: "{}"},
		{ID: 2, TemplateCode: "vaccine_due", Payload: "{}", ReadAt: &now},
	}
	svc := NewService(repo, nil, WithIntegrations(fakeIntegrations{}))

	if _, err := svc.Messages("wxB", me, 1, 20); errCode(err) != errcode.Unauthenticated {
		t.Fatalf("another tenant's AppID: %v", err)
	}
	list, err := svc.Messages("wxA", me, 2, 10)
	if err != nil || len(list) != 2 || list[0].Read || !list[1].Read {
		t.Fatalf("messages: %+v %v", list, err)
	}
	// Only notifications meant for customers, of this customer.
	if got := fmt.Sprint(repo.messageCall); got != "[1 1 appointment_confirmed,visit_reminder,vaccine_due 10 10]" {
		t.Fatalf("list call: %s", got)
	}
	if n, _ := svc.UnreadMessages("wxA", me); n != 1 {
		t.Fatalf("unread = %d", n)
	}
	if err := svc.ReadMessages("wxA", me); err != nil {
		t.Fatal(err)
	}
	if n, _ := svc.UnreadMessages("wxA", me); n != 0 {
		t.Fatalf("unread after reading = %d", n)
	}
}
