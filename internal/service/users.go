package service

import (
	"context"
	"errors"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

type UserService struct {
	users UserRepo
}

func NewUserService(users UserRepo) *UserService {
	return &UserService{users: users}
}

func (s *UserService) Get(ctx context.Context, userID string) (User, error) {
	if strings.TrimSpace(userID) == "" {
		return User{}, errors.New("user_id is required")
	}
	return s.users.GetByID(ctx, userID)
}

func (s *UserService) ListCreditLedger(ctx context.Context, userID string, kind *string, limit *int32, offset *int32) ([]CreditLedgerEntry, error) {
	if strings.TrimSpace(userID) == "" {
		return nil, errors.New("user_id is required")
	}
	if kind != nil {
		v := strings.TrimSpace(*kind)
		if v == "" {
			kind = nil
		} else {
			switch v {
			case "earn", "spend", "adjust":
			default:
				return nil, errors.New("invalid kind")
			}
			kind = &v
		}
	}
	return s.users.ListCreditLedger(ctx, userID, kind, limit, offset)
}

func (s *UserService) Update(ctx context.Context, userID string, nickname *string, avatarAssetID *string) (User, error) {
	if strings.TrimSpace(userID) == "" {
		return User{}, errors.New("user_id is required")
	}
	if nickname != nil {
		v := strings.TrimSpace(*nickname)
		*nickname = v
	}
	if avatarAssetID != nil {
		v := strings.TrimSpace(*avatarAssetID)
		*avatarAssetID = v
		if v != "" && (strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://")) {
			normalized, err := normalizeOptionalHTTPSURLForField(avatarAssetID, "avatar_asset_id")
			if err != nil {
				return User{}, err
			}
			if normalized == nil {
				return User{}, errors.New("avatar_asset_id cannot be empty")
			}
			avatarAssetID = normalized
		}
	}
	return s.users.UpdateProfile(ctx, userID, nickname, avatarAssetID)
}

func (s *UserService) SetPassword(ctx context.Context, userID string, password string) error {
	if strings.TrimSpace(userID) == "" {
		return errors.New("user_id is required")
	}
	password = strings.TrimSpace(password)
	if password == "" {
		return errors.New("password is required")
	}
	if len(password) < 8 {
		return errors.New("password must be at least 8 characters")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.users.SetPasswordHash(ctx, userID, string(hash))
}
