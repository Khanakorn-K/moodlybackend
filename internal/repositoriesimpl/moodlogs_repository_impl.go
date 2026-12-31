package repositoriesimpl

import (
	"fmt"
	"moodly/internal/domain/entities"
	"moodly/internal/domain/repositories"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type MoodLogRepository struct {
	db    *gorm.DB
	redis *redis.Client
}

func NewMoodLogsRepository(db *gorm.DB, redis *redis.Client) repositories.MoodLogRepositoryInterface {
	return &MoodLogRepository{db: db, redis: redis}
}

func (r *MoodLogRepository) CreateMoodLog(moodLog *entities.MoodLogEntity) error {
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(moodLog).Error; err != nil {
			return err
		}
		return recordStreak(tx, moodLog.UserID, moodLog.CreatedAt)
	})
	if err != nil {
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
		Where("datetime(created_at) >= datetime(?)", date).
		Where("datetime(created_at) < datetime(?)", date.AddDate(0, 0, 1)).
		Order("julianday(created_at) DESC, id DESC").Find(&moodLogs).Error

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

func (r *MoodLogRepository) UpdateMoodLog(moodLog *entities.MoodLogEntity, writeNote bool) error {
	updates := map[string]any{"mood": moodLog.Mood, "causes": moodLog.Causes}
	if writeNote {
		updates["note"] = moodLog.Note
	}
	result := r.db.Model(moodLog).Clauses(clause.Returning{}).
		Where("id = ? AND user_id = ?", moodLog.ID, moodLog.UserID).
		Updates(updates)

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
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
		return gorm.ErrRecordNotFound
	}

	invalidateUserMoodCaches(r.redis, userID)
	return nil
}

func moodLogsDateCacheKey(userID uint, date time.Time) string {
	return fmt.Sprintf("mood_logs:user:%d:date:%s", userID, date.Format("2006-01-02"))
}

func (r *MoodLogRepository) FindMoodLogs(userID uint, from, to time.Time, mood int) ([]entities.MoodLogEntity, error) {
	q := r.db.Where("user_id = ?", userID)
	if !from.IsZero() {
		q = q.Where("datetime(created_at) >= datetime(?)", from)
	}
	if !to.IsZero() {
		q = q.Where("datetime(created_at) < datetime(?)", to.AddDate(0, 0, 1))
	}
	if mood != 0 {
		q = q.Where("mood = ?", mood)
	}
	var logs []entities.MoodLogEntity
	err := q.Order("julianday(created_at) DESC, id DESC").Find(&logs).Error
	return logs, err
}

// Advance at most once per journal day. A backdated entry must not rewind the streak.
func recordStreak(tx *gorm.DB, userID uint, createdAt time.Time) error {
	day := createdAt.In(time.FixedZone("ICT", 7*60*60))
	today := day.Format(time.DateOnly)
	var streak entities.StreakEntity
	err := tx.Where("user_id = ?", userID).Take(&streak).Error
	if err == gorm.ErrRecordNotFound {
		return tx.Create(&entities.StreakEntity{UserID: userID, CurrentStreak: 1, LongestStreak: 1, LastLogDate: today}).Error
	}
	if err != nil {
		return err
	}
	if today <= streak.LastLogDate {
		return nil
	}
	if day.AddDate(0, 0, -1).Format(time.DateOnly) == streak.LastLogDate {
		streak.CurrentStreak++
	} else {
		streak.CurrentStreak = 1
	}
	streak.LongestStreak = max(streak.CurrentStreak, streak.LongestStreak)
	streak.LastLogDate = today
	return tx.Save(&streak).Error
}
