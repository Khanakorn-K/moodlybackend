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

func (r *AuthRepositoryImpl) FindByEmail(email string) (*entities.UserEntity, error) {
	key := authUserEmailCacheKey(email)

	// 1. ลองอ่านจาก Redis ก่อน (Cache Hit)
	if cached, ok := getCache[cachedUser](r.redis, key); ok {
		return cached.toEntity(), nil
	}

	// 2. ถ้าไม่มีใน Redis ค่อยไปดึงจาก DB (Cache Miss)
	var user entities.UserEntity
	err := r.db.Where("email = ?", email).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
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

func authUserEmailCacheKey(email string) string {
	return fmt.Sprintf("auth:user:email:%s", strings.ToLower(strings.TrimSpace(email)))
}
