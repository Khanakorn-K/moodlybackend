package repositoriesimpl

import (
	"errors"
	"fmt"
	"moodly/internal/domain/entities"
	"moodly/internal/domain/repositories"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

type AuthRepositoryImpl struct {
	db    *gorm.DB
	redis *redis.Client
}

func NewAuthRepositoryImpl(db *gorm.DB, redis *redis.Client) repositories.AuthRepositoryInterface {
	return &AuthRepositoryImpl{db: db, redis: redis}
}

// cachedUser mirrors UserEntity without json:"-" on Password so cached login lookups keep the password hash.
type cachedUser struct {
	ID        uint      `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Password  *string   `json:"password,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func newCachedUser(user *entities.UserEntity) cachedUser {
	return cachedUser{
		ID:        user.ID,
		Name:      user.Name,
		Email:     user.Email,
		Password:  user.Password,
		CreatedAt: user.CreatedAt,
		UpdatedAt: user.UpdatedAt,
	}
}

func (c *cachedUser) toEntity() *entities.UserEntity {
	return &entities.UserEntity{
		ID:        c.ID,
		Name:      c.Name,
		Email:     c.Email,
		Password:  c.Password,
		CreatedAt: c.CreatedAt,
		UpdatedAt: c.UpdatedAt,
	}
}

// cachedOAuthAccount mirrors OAuthAccountEntity without json:"-" on token fields.
type cachedOAuthAccount struct {
	ID                uint       `json:"id"`
	UserID            uint       `json:"user_id"`
	Provider          string     `json:"provider"`
	ProviderAccountID string     `json:"provider_account_id"`
	AccessToken       string     `json:"access_token,omitempty"`
	RefreshToken      string     `json:"refresh_token,omitempty"`
	ExpiresAt         *time.Time `json:"expires_at,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

func newCachedOAuthAccount(account *entities.OAuthAccountEntity) cachedOAuthAccount {
	return cachedOAuthAccount{
		ID:                account.ID,
		UserID:            account.UserID,
		Provider:          account.Provider,
		ProviderAccountID: account.ProviderAccountID,
		AccessToken:       account.AccessToken,
		RefreshToken:      account.RefreshToken,
		ExpiresAt:         account.ExpiresAt,
		CreatedAt:         account.CreatedAt,
		UpdatedAt:         account.UpdatedAt,
	}
}

func (c *cachedOAuthAccount) toEntity() *entities.OAuthAccountEntity {
	return &entities.OAuthAccountEntity{
		ID:                c.ID,
		UserID:            c.UserID,
		Provider:          c.Provider,
		ProviderAccountID: c.ProviderAccountID,
		AccessToken:       c.AccessToken,
		RefreshToken:      c.RefreshToken,
		ExpiresAt:         c.ExpiresAt,
		CreatedAt:         c.CreatedAt,
		UpdatedAt:         c.UpdatedAt,
	}
}

func (r *AuthRepositoryImpl) FindByEmail(email string) (*entities.UserEntity, error) {
	key := authUserEmailCacheKey(email)

	// 1. ลองอ่านจาก Redis ก่อน (Cache Hit)
	if cached, ok := getCache[cachedUser](r.redis, key); ok {
		return cached.toEntity(), nil
	}

	// 2. ถ้าไม่มีใน Redis ค่อยไปดึงจาก DB (Cache Miss)
	var user entities.UserEntity
	err := r.db.Where("email = ?", email).First(&user).Error
	if err != nil {
		return nil, err
	}

	// 3. เก็บลง Redis ไว้ใช้รอบถัดไป (ตั้งอายุ 10 นาที)
	setCache(r.redis, key, newCachedUser(&user), defaultCacheTTL)

	return &user, nil
}

func (r *AuthRepositoryImpl) CreateUser(user *entities.UserEntity) error {
	if err := r.db.Create(user).Error; err != nil {
		return err
	}

	deleteCacheKeys(r.redis, authUserEmailCacheKey(user.Email))
	return nil
}

func (r *AuthRepositoryImpl) FindOrCreateOAuthAccount(
	userID uint,
	provider string,
	providerAccountID string,
) (*entities.OAuthAccountEntity, error) {
	key := authOAuthCacheKey(provider, providerAccountID)

	// 1. ลองอ่านจาก Redis ก่อน (Cache Hit)
	if cached, ok := getCache[cachedOAuthAccount](r.redis, key); ok {
		account := cached.toEntity()
		if account.UserID != userID {
			return nil, errors.New("oauth account already linked to another user")
		}
		return account, nil
	}

	// 2. ถ้าไม่มีใน Redis ค่อยไปดึงจาก DB (Cache Miss)
	var account entities.OAuthAccountEntity

	err := r.db.
		Where("provider = ? AND provider_account_id = ?", provider, providerAccountID).
		First(&account).Error

	if err == nil {
		if account.UserID != userID {
			return nil, errors.New("oauth account already linked to another user")
		}

		// 3. เก็บลง Redis ไว้ใช้รอบถัดไป (ตั้งอายุ 10 นาที)
		setCache(r.redis, key, newCachedOAuthAccount(&account), defaultCacheTTL)
		return &account, nil
	}

	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	account = entities.OAuthAccountEntity{
		UserID:            userID,
		Provider:          provider,
		ProviderAccountID: providerAccountID,
	}

	if err := r.db.Create(&account).Error; err != nil {
		return nil, err
	}

	// 3. เก็บลง Redis ไว้ใช้รอบถัดไป (ตั้งอายุ 10 นาที)
	setCache(r.redis, key, newCachedOAuthAccount(&account), defaultCacheTTL)

	return &account, nil
}

func authUserEmailCacheKey(email string) string {
	return fmt.Sprintf("auth:user:email:%s", strings.ToLower(strings.TrimSpace(email)))
}

func authOAuthCacheKey(provider string, providerAccountID string) string {
	return fmt.Sprintf(
		"auth:oauth:%s:%s",
		strings.ToLower(strings.TrimSpace(provider)),
		strings.TrimSpace(providerAccountID),
	)
}
