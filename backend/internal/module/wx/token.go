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
}

// WithTokenSecret sets the HMAC secret used to sign customer tokens.
func WithTokenSecret(secret string) Option {
	return func(s *Service) {
		s.tokenSecret = secret
	}
}

func (s *Service) issueCustomerToken(customerID int64) (string, error) {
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
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(s.tokenSecret))
}

// ParseCustomerToken validates a customer token and returns the customer ID.
func (s *Service) ParseCustomerToken(tokenStr string) (int64, error) {
	if s.tokenSecret == "" {
		return 0, errTokenNotConfigured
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
	if err != nil || !token.Valid {
		return 0, errors.New("invalid customer token")
	}
	if claims.CustomerID <= 0 {
		return 0, errors.New("invalid customer token")
	}
	return claims.CustomerID, nil
}
