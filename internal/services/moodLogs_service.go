package services

import (
	"errors"
	"moodly/internal/domain/entities"
	"moodly/internal/domain/repositories"
	"strings"
	"time"
)

type MoodLogsServiceInterface interface {
	CreateMoodLog(moodLog *entities.MoodLogEntity) error
	GetMoodLogsByDate(userID uint, date string) ([]entities.MoodLogEntity, error)
	UpdateMoodLog(moodLog *entities.MoodLogEntity) error
	DeleteMoodLog(id uint, userID uint) error
}

type moodLogsService struct {
	repo repositories.MoodLogRepositoryInterface
}

func NewMoodLogsService(repo repositories.MoodLogRepositoryInterface) MoodLogsServiceInterface {
	return &moodLogsService{repo: repo}
}

func (s *moodLogsService) CreateMoodLog(moodLog *entities.MoodLogEntity) error {
	moodLog.Note = strings.TrimSpace(moodLog.Note)
	moodLog.Causes = strings.TrimSpace(moodLog.Causes)

	if moodLog.UserID == 0 {
		return errors.New("user id is required")
	}

	if err := validateMood(moodLog.Mood); err != nil {
		return err
	}

	if moodLog.Causes == "" {
		return errors.New("causes is required")
	}

	return s.repo.CreateMoodLog(moodLog)
}

func (s *moodLogsService) GetMoodLogsByDate(userID uint, date string) ([]entities.MoodLogEntity, error) {
	date = strings.TrimSpace(date)

	if userID == 0 {
		return nil, errors.New("user id is required")
	}

	if date == "" {
		return nil, errors.New("date is required")
	}

	parsedDate, err := time.Parse("2006-01-02", date)
	if err != nil {
		return nil, ErrInvalidDateFormat
	}

	return s.repo.FindMoodLogsByDate(userID, parsedDate)
}

func (s *moodLogsService) UpdateMoodLog(moodLog *entities.MoodLogEntity) error {
	moodLog.Note = strings.TrimSpace(moodLog.Note)
	moodLog.Causes = strings.TrimSpace(moodLog.Causes)

	if moodLog.ID == 0 {
		return errors.New("mood log id is required")
	}

	if moodLog.UserID == 0 {
		return errors.New("user id is required")
	}

	if err := validateMood(moodLog.Mood); err != nil {
		return err
	}

	if moodLog.Causes == "" {
		return errors.New("causes is required")
	}

	return s.repo.UpdateMoodLog(moodLog)
}

func (s *moodLogsService) DeleteMoodLog(id uint, userID uint) error {
	if id == 0 {
		return errors.New("mood log id is required")
	}

	if userID == 0 {
		return errors.New("user id is required")
	}

	return s.repo.DeleteMoodLog(id, userID)
}

func validateMood(mood int) error {
	if mood < 1 || mood > 5 {
		return errors.New("mood must be between 1 and 5")
	}

	return nil
}
