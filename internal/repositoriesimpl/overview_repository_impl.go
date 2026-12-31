package repositoriesimpl

import (
	"fmt"
	"moodly/internal/domain/entities"
	"moodly/internal/domain/repositories"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

type OverviewRepositoryImpl struct {
	db    *gorm.DB
	redis *redis.Client
}

func NewOverviewRepositoryImpl(db *gorm.DB, redis *redis.Client) repositories.OverviewRepositoryInterface {
	return &OverviewRepositoryImpl{db: db, redis: redis}
}

func (r *OverviewRepositoryImpl) FindMoodLogsByDateRange(
	userID uint,
	startDate time.Time,
	endDate time.Time,
) ([]entities.MoodLogEntity, error) {
	key := overviewDateRangeCacheKey(userID, startDate, endDate)

	// 1. ลองอ่านจาก Redis ก่อน (Cache Hit)
	if cached, ok := getCache[[]entities.MoodLogEntity](r.redis, key); ok {
		return *cached, nil
	}

	// 2. ถ้าไม่มีใน Redis ค่อยไปดึงจาก DB (Cache Miss)
	var moodLogs []entities.MoodLogEntity

	err := r.db.
		Where("user_id = ?", userID).
		Where("datetime(created_at) >= datetime(?)", startDate).
		Where("datetime(created_at) < datetime(?)", endDate.AddDate(0, 0, 1)).
		Order("julianday(created_at) ASC, id ASC").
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

func overviewDateRangeCacheKey(userID uint, startDate time.Time, endDate time.Time) string {
	return fmt.Sprintf(
		"overview:user:%d:range:%s:%s",
		userID,
		startDate.Format("2006-01-02"),
		endDate.Format("2006-01-02"),
	)
}
