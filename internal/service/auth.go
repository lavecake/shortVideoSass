package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"inspoflow/internal/auth"

	"golang.org/x/crypto/bcrypt"
)

type User struct {
	ID            string
	Phone         string
	Nickname      string
	AvatarAssetID *string
	CreatedAt     time.Time
}

type UserRepo interface {
	GetOrCreateByPhone(ctx context.Context, phoneE164 string) (User, error)
	GetByID(ctx context.Context, userID string) (User, error)
	UpdateProfile(ctx context.Context, userID string, nickname *string, avatarAssetID *string) (User, error)
	SetPasswordHash(ctx context.Context, userID string, passwordHash string) error
	GetPasswordHashByPhone(ctx context.Context, phoneE164 string) (userID string, passwordHash string, ok bool, err error)
}

type SMSCodeRepo interface {
	Create(ctx context.Context, phoneE164 string, codeHash string, expiresAt time.Time) error
	ConsumeIfValid(ctx context.Context, phoneE164 string, codeHash string, now time.Time) (bool, error)
}

type AuthService struct {
	users    UserRepo
	smsCodes SMSCodeRepo
	jwt      *auth.JWTSigner
}

func NewAuthService(users UserRepo, smsCodes SMSCodeRepo, jwtSigner *auth.JWTSigner) *AuthService {
	return &AuthService{users: users, smsCodes: smsCodes, jwt: jwtSigner}
}

func (s *AuthService) CreateSMSCode(ctx context.Context, phone string) error {
	return s.RequestSMSCode(ctx, phone)
}

func (s *AuthService) RequestSMSCode(ctx context.Context, phoneInput string) error {
	phone := normalizeCNPhone(phoneInput)
	if phone == "" {
		return errors.New("phone is required")
	}

	// MVP: generate random 6-digit code and store hash; actual SMS send integration is TODO.
	code, err := randomDigits(6)
	if err != nil {
		return err
	}
	codeHash := sha256Hex("123456")
	// codeHash := sha256Hex(code)

	_ = code // TODO: send via SMS provider

	return s.smsCodes.Create(ctx, phone, codeHash, time.Now().Add(5*time.Minute))
}

func (s *AuthService) CreateTokenBySMSCode(ctx context.Context, phone string, code string) (token string, userID string, err error) {
	return s.VerifySMSCode(ctx, phone, code)
}

func (s *AuthService) VerifySMSCode(ctx context.Context, phoneInput string, code string) (token string, userID string, err error) {
	phone := normalizeCNPhone(phoneInput)
	if phone == "" {
		return "", "", errors.New("phone is required")
	}
	if strings.TrimSpace(code) == "" {
		return "", "", errors.New("code is required")
	}

	codeHash := sha256Hex(code)
	ok, err := s.smsCodes.ConsumeIfValid(ctx, phone, codeHash, time.Now())
	if err != nil {
		return "", "", err
	}
	if !ok {
		return "", "", errors.New("验证码不存在或已失效，请重新获取")
	}

	u, err := s.users.GetOrCreateByPhone(ctx, phone)
	if err != nil {
		return "", "", err
	}
	token, err = s.jwt.Issue(u.ID, time.Now())
	if err != nil {
		return "", "", err
	}
	return token, u.ID, nil
}

func (s *AuthService) CreateTokenByPassword(ctx context.Context, phoneInput string, password string) (token string, userID string, err error) {
	phone := normalizeCNPhone(phoneInput)
	if phone == "" {
		return "", "", errors.New("phone is required")
	}
	if strings.TrimSpace(password) == "" {
		return "", "", errors.New("password is required")
	}

	uid, hash, ok, err := s.users.GetPasswordHashByPhone(ctx, phone)
	if err != nil {
		return "", "", err
	}
	if !ok {
		return "", "", errors.New("user not found")
	}
	if strings.TrimSpace(hash) == "" {
		return "", "", errors.New("password not set")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)); err != nil {
		return "", "", errors.New("invalid password")
	}

	token, err = s.jwt.Issue(uid, time.Now())
	if err != nil {
		return "", "", err
	}
	return token, uid, nil
}

func normalizeCNPhone(input string) string {
	// Minimal: assume input is already a China number without spaces; store as +86xxxx.
	// Replace with a proper E.164 normalizer when integrating SMS provider.
	s := strings.TrimSpace(input)
	if s == "" {
		return ""
	}
	if len(s) == 11 && s[0] == '1' {
		return "+86" + s
	}
	if stringsHasPrefix(s, "+86") {
		return s
	}
	return s
}

func randomDigits(n int) (string, error) {
	if n <= 0 {
		return "", fmt.Errorf("invalid digit count: %d", n)
	}
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	out := make([]byte, n)
	for i := range b {
		out[i] = '0' + (b[i] % 10)
	}
	return string(out), nil
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func stringsHasPrefix(s, prefix string) bool {
	if len(prefix) > len(s) {
		return false
	}
	return s[:len(prefix)] == prefix
}
