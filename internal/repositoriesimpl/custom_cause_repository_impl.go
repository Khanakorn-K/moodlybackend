package repositoriesimpl

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/mattn/go-sqlite3"
	"moodly/internal/domain/entities"
	"moodly/internal/domain/repositories"
	"moodly/utils"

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
		return causeWriteError(err)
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
	err := r.db.Where("user_id = ?", userID).Order("created_at DESC, id DESC").Find(&causes).Error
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

func causeWriteError(err error) error {
	var sqliteErr sqlite3.Error
	if errors.Is(err, gorm.ErrDuplicatedKey) || (errors.As(err, &sqliteErr) && sqliteErr.ExtendedCode == sqlite3.ErrConstraintUnique) {
		return repositories.ErrDuplicateCause
	}
	return err
}

func (r *CustomCauseRepositoryImpl) Update(cause *entities.CustomCauseEntity) error {
	return r.change(cause.ID, cause.UserID, cause)
}

func (r *CustomCauseRepositoryImpl) Delete(id uint, userID uint) error {
	return r.change(id, userID, nil)
}

// The name is embedded in mood records. Change the cause and all matching records atomically.
func (r *CustomCauseRepositoryImpl) change(id, userID uint, replacement *entities.CustomCauseEntity) error {
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var existing entities.CustomCauseEntity
		if err := tx.Where("id = ? AND user_id = ?", id, userID).First(&existing).Error; err != nil {
			return err
		}
		oldName := existing.Name
		if replacement != nil {
			if err := tx.Model(&existing).Update("name", replacement.Name).Error; err != nil {
				return causeWriteError(err)
			}
			*replacement = existing
		} else if err := tx.Delete(&existing).Error; err != nil {
			return err
		}

		// Compare parsed entries exactly, including names containing commas and quotes.
		var batch []entities.MoodLogEntity
		return tx.Where("user_id = ?", userID).Select("id", "causes").FindInBatches(&batch, 200, func(_ *gorm.DB, _ int) error {
			for _, row := range batch {
				names := utils.ParseCauses(row.Causes)
				matched := false
				for i, name := range names {
					if name == oldName {
						matched = true
						if replacement != nil {
							names[i] = replacement.Name
						}
					}
				}
				if !matched {
					continue
				}
				q := tx.Where("id = ? AND user_id = ?", row.ID, userID)
				if replacement == nil {
					if err := q.Delete(&entities.MoodLogEntity{}).Error; err != nil {
						return err
					}
				} else {
					data, err := json.Marshal(names)
					if err != nil {
						return err
					}
					if err := q.Model(&entities.MoodLogEntity{}).Update("causes", string(data)).Error; err != nil {
						return err
					}
				}
			}
			return nil
		}).Error
	})
	if err != nil {
		return err
	}
	r.clearCache(userID)
	invalidateUserMoodCaches(r.redis, userID)
	return nil
}

func (r *CustomCauseRepositoryImpl) clearCache(userID uint) {
	deleteCacheKeys(r.redis, customCausesCacheKey(userID))
}

func customCausesCacheKey(userID uint) string {
	return fmt.Sprintf("custom_causes:user:%d", userID)
}
