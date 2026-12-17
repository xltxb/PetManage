package wx

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	customerTokenAudience = "wx-customer"
	customerTokenTTL      = 7 * 24 * time.Hour
)

var errTokenNotConfigured = errors.New("wx token secret not configured")

type customerClaims struct {
	jwt.RegisteredClaims
	CustomerID int64 `json:"cid"`
	TenantID   int64 `json:"tid"`
}

// WithTokenSecret sets the HMAC secret used to sign customer tokens.
func WithTokenSecret(secret string) Option {
	return func(s *Service) {
		s.tokenSecret = secret
	}
}

func (s *Service) issueCustomerToken(tenantID, customerID int64) (string, error) {
	if s.tokenSecret == "" {
		return "", errTokenNotConfigured
	}
	now := time.Now()
	claims := customerClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Audience:  jwt.ClaimStrings{customerTokenAudience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(customerTokenTTL)),
		},
		CustomerID: customerID,
		TenantID:   tenantID,
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(s.tokenSecret))
}

// CustomerIdentity is who a customer token was issued to.
type CustomerIdentity struct {
	TenantID   int64
	CustomerID int64
}

// ParseCustomerToken validates a customer token. Tokens issued before
// multi-tenancy carry no tenant and are refused: the customer logs in again.
func (s *Service) ParseCustomerToken(tokenStr string) (CustomerIdentity, error) {
	if s.tokenSecret == "" {
		return CustomerIdentity{}, errTokenNotConfigured
	}
	claims := &customerClaims{}
	token, err := jwt.ParseWithClaims(tokenStr, claims,
		func(t *jwt.Token) (interface{}, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
			}
			return []byte(s.tokenSecret), nil
		},
		jwt.WithAudience(customerTokenAudience),
		jwt.WithExpirationRequired(),
	)
	if err != nil || !token.Valid || claims.CustomerID <= 0 || claims.TenantID <= 0 {
		return CustomerIdentity{}, errors.New("invalid customer token")
	}
	return CustomerIdentity{TenantID: claims.TenantID, CustomerID: claims.CustomerID}, nil
}
