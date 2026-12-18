package wx

import (
	"errors"
	"regexp"
	"strings"

	"gorm.io/gorm"

	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/errcode"
)

// A phone as WeChat's purePhoneNumber gives it: digits, no country code.
var phonePattern = regexp.MustCompile(`^[0-9]{5,20}$`)

// hasRealPhone: a mini-program account carries a placeholder phone
// ("wx" + openid) until the customer binds a real one.
func hasRealPhone(phone string) bool {
	return phone != "" && !strings.HasPrefix(phone, "wx") && !strings.HasPrefix(phone, "merged")
}

// phoneNumber turns a getPhoneNumber code into the phone, with the tenant's
// own AppID and AppSecret. Outside production, a tenant without a
// mini-program takes the code as the phone.
func (s *Service) phoneNumber(tenantID int64, code string) (string, error) {
	if s.integrations != nil {
		appID, secret, ok, err := s.integrations.Credentials(tenantID, kindWechatMini)
		if err != nil {
			return "", apperr.Internal(err)
		}
		if ok {
			phones, can := s.exchanger.(PhoneExchanger)
			if !can {
				return "", apperr.Internal(errors.New("wx: phone exchanger not configured"))
			}
			phone, err := phones.PhoneNumber(appID, secret, code)
			if err != nil {
				return "", apperr.BadRequest("手机号验证失败，请重试")
			}
			return phone, nil
		}
	}
	if s.devLogin {
		return code, nil
	}
	return "", apperr.BadRequest("商户未配置小程序，无法验证手机号")
}

// BindPhone gives the customer the phone WeChat verified. If a member
// registered in store already has that phone, the mini-program account is
// merged into the member: pets, appointments, orders, stored value and
// points all move over, and the member is then who this WeChat user logs
// in as. A member bound to another WeChat user is left alone.
func (s *Service) BindPhone(appID string, who CustomerIdentity, req BindPhoneRequest) (*BindPhoneResponse, error) {
	tenantID, err := s.customerStoreTenant(appID, who, req.StoreID)
	if err != nil {
		return nil, err
	}
	me, err := s.repo.FindCustomer(tenantID, who.CustomerID)
	if err != nil {
		return nil, apperr.Unauthorized("无效的小程序登录态")
	}
	if hasRealPhone(me.Phone) {
		return nil, apperr.BadRequest("已绑定手机号 " + maskPhone(me.Phone))
	}
	phone, err := s.phoneNumber(tenantID, strings.TrimSpace(req.Code))
	if err != nil {
		return nil, err
	}
	if !phonePattern.MatchString(phone) {
		return nil, apperr.BadRequest("无效的手机号")
	}

	resp := &BindPhoneResponse{CustomerID: me.ID, Phone: maskPhone(phone)}
	member, err := s.repo.FindCustomerByPhone(tenantID, phone)
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		if err := s.repo.SetPhone(tenantID, me.ID, phone); err != nil {
			if errors.Is(err, ErrPhoneTaken) {
				return nil, apperr.New(errcode.ResourceConflict, "该手机号刚被登记，请重试")
			}
			return nil, apperr.Internal(err)
		}
	case err != nil:
		return nil, apperr.Internal(err)
	default:
		if member.WechatOpenID != "" && member.WechatOpenID != me.WechatOpenID {
			return nil, apperr.New(errcode.ResourceConflict, "该手机号已绑定其他微信，请到店处理")
		}
		if err := s.repo.MergeCustomer(tenantID, me.ID, member.ID); err != nil {
			if errors.Is(err, ErrAlreadyBound) {
				return nil, apperr.New(errcode.ResourceConflict, "该手机号已绑定其他微信，请到店处理")
			}
			if errors.Is(err, gorm.ErrRecordNotFound) {
				// A repeated tap: this account was merged a moment ago.
				return nil, apperr.Unauthorized("登录已失效，请重新进入")
			}
			return nil, apperr.Internal(err)
		}
		resp.CustomerID = member.ID
		resp.Merged = true
	}

	token, err := s.issueCustomerToken(tenantID, resp.CustomerID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	resp.Token = token
	return resp, nil
}
