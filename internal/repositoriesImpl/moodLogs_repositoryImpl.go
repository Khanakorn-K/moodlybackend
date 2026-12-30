package repositoriesImpl

import (
	"errors"
	"fmt"
	"moodly/internal/domain/entities"
	"moodly/internal/domain/repositories"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

type MoodLogRepository struct {
	db    *gorm.DB
	redis *redis.Client
}

func NewMoodLogsRepository(db *gorm.DB, redis *redis.Client) repositories.MoodLogRepositoryInterface {
	return &MoodLogRepository{db: db, redis: redis}
}

func (r *MoodLogRepository) CreateMoodLog(moodLog *entities.MoodLogEntity) error {
	if err := r.db.Create(moodLog).Error; err != nil {
		return err
	}

	invalidateUserMoodCaches(r.redis, moodLog.UserID)
	return nil
}

func (r *MoodLogRepository) FindMoodLogsByDate(userID uint, date time.Time) ([]entities.MoodLogEntity, error) {
	key := moodLogsDateCacheKey(userID, date)

	// 1. ลองอ่านจาก Redis ก่อน (Cache Hit)
	if cached, ok := getCache[[]entities.MoodLogEntity](r.redis, key); ok {
		return *cached, nil
	}

	// 2. ถ้าไม่มีใน Redis ค่อยไปดึงจาก DB (Cache Miss)
	var moodLogs []entities.MoodLogEntity

	err := r.db.
		Where("user_id = ?", userID).
		Where("created_at >= ?", date).
		Where("created_at < ?", date.AddDate(0, 0, 1)).
		Find(&moodLogs).Error

	if err != nil {
		return nil, err
	}

	if moodLogs == nil {
		moodLogs = []entities.MoodLogEntity{}
	}

	// 3. เก็บลง Redis ไว้ใช้รอบถัดไป (ตั้งอายุ 10 นาที)
	setCache(r.redis, key, moodLogs, defaultCacheTTL)

	return moodLogs, nil
}

func (r *MoodLogRepository) UpdateMoodLog(moodLog *entities.MoodLogEntity) error {
	result := r.db.
		Model(&entities.MoodLogEntity{}).
		Where("id = ? AND user_id = ?", moodLog.ID, moodLog.UserID).
		Updates(map[string]interface{}{
			"mood":   moodLog.Mood,
			"note":   moodLog.Note,
			"causes": moodLog.Causes,
		})

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return errors.New("mood log not found or unauthorized")
	}

	invalidateUserMoodCaches(r.redis, moodLog.UserID)
	return nil
}

func (r *MoodLogRepository) DeleteMoodLog(id uint, userID uint) error {
	result := r.db.Where("id = ? AND user_id = ?", id, userID).Delete(&entities.MoodLogEntity{})
	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return errors.New("mood log not found or unauthorized")
	}

	invalidateUserMoodCaches(r.redis, userID)
	return nil
}

func moodLogsDateCacheKey(userID uint, date time.Time) string {
	return fmt.Sprintf("mood_logs:user:%d:date:%s", userID, date.Format("2006-01-02"))
}
