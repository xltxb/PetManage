package wx

import (
	"pawprint/backend/internal/module/notification"
	"pawprint/backend/internal/pkg/apperr"
)

// subscribableCodes are the notifications a customer can receive as
// mini-program subscribe messages.
var subscribableCodes = []string{"appointment_confirmed", "visit_reminder", "vaccine_due"}

// SubscribeTemplates returns the merchant's subscribe-message template ID
// for each notification that has one, for wx.requestSubscribeMessage.
func (s *Service) SubscribeTemplates(appID string, storeID int64) (map[string]string, error) {
	tenantID, err := s.resolveTenant(appID, storeID)
	if err != nil {
		return nil, err
	}
	return s.subscribeTemplates(tenantID)
}

func (s *Service) subscribeTemplates(tenantID int64) (map[string]string, error) {
	out := map[string]string{}
	if s.integrations == nil {
		return out, nil
	}
	extra, err := s.integrations.Extra(tenantID, kindWechatMini)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	for _, code := range subscribableCodes {
		if tpl, ok := notification.TemplateFor(extra, code); ok {
			out[code] = tpl.ID
		}
	}
	return out, nil
}

// Subscribe records the templates the customer allowed in
// wx.requestSubscribeMessage: one message of each may now be sent.
// Template IDs that are not the merchant's are ignored.
func (s *Service) Subscribe(appID string, who CustomerIdentity, req SubscribeRequest) (int, error) {
	tenantID, err := s.customerStoreTenant(appID, who, req.StoreID)
	if err != nil {
		return 0, err
	}
	templates, err := s.subscribeTemplates(tenantID)
	if err != nil {
		return 0, err
	}
	accepted := map[string]bool{}
	for _, id := range req.Accepted {
		accepted[id] = true
	}
	var codes []string
	for code, id := range templates {
		if accepted[id] {
			codes = append(codes, code)
		}
	}
	if len(codes) == 0 {
		return 0, nil
	}
	if err := s.repo.AddSubscriptions(tenantID, who.CustomerID, codes); err != nil {
		return 0, apperr.Internal(err)
	}
	return len(codes), nil
}
