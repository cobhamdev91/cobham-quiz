package auth

import (
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/clock"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
)

type accessClaims struct {
	Role         string `json:"role"`
	IsGuest      bool   `json:"is_guest,omitempty"`
	GuestName    string `json:"guest_name,omitempty"`
	RoomCode     string `json:"room_code,omitempty"`
	IssuedAtNano int64  `json:"iat_ns"`
	jwt.RegisteredClaims
}

type tokenManager struct {
	secret    []byte
	accessTTL time.Duration
	clk       clock.Clock
}

func newTokenManager(secret string, accessTTL time.Duration, clk clock.Clock) *tokenManager {
	if clk == nil {
		clk = clock.RealClock{}
	}
	if accessTTL <= 0 {
		accessTTL = 15 * time.Minute
	}
	return &tokenManager{
		secret:    []byte(secret),
		accessTTL: accessTTL,
		clk:       clk,
	}
}

func (m *tokenManager) issueAccessToken(p contracts.Principal) (string, error) {
	now := m.clk.Now()
	claims := accessClaims{
		Role:         p.Role,
		IsGuest:      p.IsGuest,
		GuestName:    p.GuestName,
		RoomCode:     p.RoomCode,
		IssuedAtNano: now.UnixNano(),
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   p.UserID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(m.accessTTL)),
			ID:        uuid.NewString(),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(m.secret)
	if err != nil {
		return "", fmt.Errorf("sign access jwt: %w", err)
	}
	return signed, nil
}

func (m *tokenManager) parseAccessToken(raw string) (accessClaims, uuid.UUID, error) {
	var claims accessClaims
	parsed, err := jwt.ParseWithClaims(
		raw,
		&claims,
		func(t *jwt.Token) (any, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
			}
			return m.secret, nil
		},
		jwt.WithTimeFunc(m.clk.Now),
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
	)
	if err != nil || !parsed.Valid {
		return accessClaims{}, uuid.Nil, fmt.Errorf("invalid access jwt: %w", err)
	}
	uid, err := uuid.Parse(claims.Subject)
	if err != nil {
		return accessClaims{}, uuid.Nil, fmt.Errorf("invalid jwt subject uuid: %w", err)
	}
	return claims, uid, nil
}
