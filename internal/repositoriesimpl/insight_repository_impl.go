package repositoriesimpl

import (
	"fmt"
	"moodly/internal/domain/entities"
	"moodly/internal/domain/repositories"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

type InsightRepositoryImpl struct {
	db    *gorm.DB
	redis *redis.Client
}

func NewInsightRepositoryImpl(db *gorm.DB, redis *redis.Client) repositories.InsightRepositoryInterface {
	return &InsightRepositoryImpl{db: db, redis: redis}
}

func (r *InsightRepositoryImpl) FindInsightLogs(
	userID uint,
	selectedDate *time.Time,
) ([]entities.MoodLogEntity, error) {
	key := insightLogsCacheKey(userID, selectedDate)

	// 1. ลองอ่านจาก Redis ก่อน (Cache Hit)
	if cached, ok := getCache[[]entities.MoodLogEntity](r.redis, key); ok {
		return *cached, nil
	}

	// 2. ถ้าไม่มีใน Redis ค่อยไปดึงจาก DB (Cache Miss)
	var moodLogs []entities.MoodLogEntity

	query := r.db.Where("user_id = ?", userID)

	if selectedDate != nil {
		startDate := *selectedDate
		endDate := startDate.AddDate(0, 0, 1)

		query = query.Where("datetime(created_at) >= datetime(?) AND datetime(created_at) < datetime(?)", startDate, endDate)
	}

	if err := query.Find(&moodLogs).Error; err != nil {
		return nil, err
	}

	if moodLogs == nil {
		moodLogs = []entities.MoodLogEntity{}
	}

	// 3. เก็บลง Redis ไว้ใช้รอบถัดไป (ตั้งอายุ 10 นาที)
	setCache(r.redis, key, moodLogs, defaultCacheTTL)

	return moodLogs, nil
}

func insightLogsCacheKey(userID uint, selectedDate *time.Time) string {
	if selectedDate == nil {
		return fmt.Sprintf("insights:user:%d:all", userID)
	}

	return fmt.Sprintf("insights:user:%d:date:%s", userID, selectedDate.Format("2006-01-02"))
}
