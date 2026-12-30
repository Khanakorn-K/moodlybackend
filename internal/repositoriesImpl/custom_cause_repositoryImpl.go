package repositoriesImpl

import (
	"errors"
	"fmt"
	"moodly/internal/domain/entities"
	"moodly/internal/domain/repositories"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

type CustomCauseRepositoryImpl struct {
	db    *gorm.DB
	redis *redis.Client
}

func NewCustomCauseRepositoryImpl(db *gorm.DB, redis *redis.Client) repositories.CustomCauseRepositoryInterface {
	return &CustomCauseRepositoryImpl{db: db, redis: redis}
}

func (r *CustomCauseRepositoryImpl) Create(cause *entities.CustomCauseEntity) error {
	if err := r.db.Create(cause).Error; err != nil {
		return err
	}

	r.clearCache(cause.UserID)
	return nil
}

func (r *CustomCauseRepositoryImpl) FindByUserID(userID uint) (*[]entities.CustomCauseEntity, error) {
	key := customCausesCacheKey(userID)

	// 1. ลองอ่านจาก Redis ก่อน (Cache Hit)
	if causes, ok := getCache[[]entities.CustomCauseEntity](r.redis, key); ok {
		return causes, nil
	}

	// 2. ถ้าไม่มีใน Redis ค่อยไปดึงจาก DB (Cache Miss)
	var causes []entities.CustomCauseEntity
	err := r.db.Where("user_id = ?", userID).Find(&causes).Error
	if err != nil {
		return nil, err
	}

	// 3. เก็บลง Redis ไว้ใช้รอบถัดไป (ตั้งอายุ 10 นาที)
	setCache(r.redis, key, causes, defaultCacheTTL)

	return &causes, nil
}

func (r *CustomCauseRepositoryImpl) FindByID(id uint, userID uint) (*entities.CustomCauseEntity, error) {
	var cause entities.CustomCauseEntity

	err := r.db.Where("id = ? AND user_id = ?", id, userID).First(&cause).Error
	if err != nil {
		return nil, err
	}

	return &cause, nil
}

func (r *CustomCauseRepositoryImpl) Update(cause *entities.CustomCauseEntity) error {
	result := r.db.
		Model(&entities.CustomCauseEntity{}).
		Where("id = ? AND user_id = ?", cause.ID, cause.UserID).
		Updates(map[string]interface{}{
			"name": cause.Name,
		})
	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return errors.New("cause not found or unauthorized")
	}

	r.clearCache(cause.UserID)
	return nil
}

func (r *CustomCauseRepositoryImpl) Delete(id uint, userID uint) error {
	result := r.db.Where("id = ? AND user_id = ?", id, userID).Delete(&entities.CustomCauseEntity{})
	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return errors.New("cause not found or unauthorized")
	}

	r.clearCache(userID)
	return nil
}

func (r *CustomCauseRepositoryImpl) clearCache(userID uint) {
	deleteCacheKeys(r.redis, customCausesCacheKey(userID))
}

func customCausesCacheKey(userID uint) string {
	return fmt.Sprintf("custom_causes:user:%d", userID)
}
