package auth

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type JWTSigner struct {
	secret []byte
	issuer string
	ttl    time.Duration
}

type Claims struct {
	UserID string `json:"uid"`
	jwt.RegisteredClaims
}

func NewJWTSigner(secret, issuer string, ttl time.Duration) (*JWTSigner, error) {
	if secret == "" {
		return nil, errors.New("JWT_SECRET is empty")
	}
	if issuer == "" {
		return nil, errors.New("JWT_ISSUER is empty")
	}
	if ttl <= 0 {
		return nil, errors.New("JWT_TTL_SECONDS must be > 0")
	}
	return &JWTSigner{secret: []byte(secret), issuer: issuer, ttl: ttl}, nil
}

func (s *JWTSigner) Issue(userID string, now time.Time) (string, error) {
	claims := Claims{
		UserID: userID,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    s.issuer,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(s.ttl)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(s.secret)
}

func (s *JWTSigner) Parse(tokenString string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (any, error) {
		return s.secret, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	if err != nil {
		return nil, err
	}
	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, errors.New("invalid token")
	}
	return claims, nil
}

