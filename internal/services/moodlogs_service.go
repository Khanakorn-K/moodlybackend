package services

import (
	"errors"
	"moodly/internal/domain/entities"
	"moodly/internal/domain/repositories"
	"strconv"
	"strings"
	"time"
)

type MoodLogsServiceInterface interface {
	CreateMoodLog(moodLog *entities.MoodLogEntity) error
	GetMoodLogs(userID uint, start, end, mood string) ([]entities.MoodLogEntity, error)
	UpdateMoodLog(moodLog *entities.MoodLogEntity, writeNote bool) error
	DeleteMoodLog(id uint, userID uint) error
}

type moodLogsService struct {
	repo repositories.MoodLogRepositoryInterface
}

func NewMoodLogsService(repo repositories.MoodLogRepositoryInterface) MoodLogsServiceInterface {
	return &moodLogsService{repo: repo}
}

func (s *moodLogsService) CreateMoodLog(moodLog *entities.MoodLogEntity) error {
	moodLog.Causes = strings.TrimSpace(moodLog.Causes)

	if moodLog.UserID == 0 {
		return errors.New("user id is required")
	}

	if err := validateMood(moodLog.Mood); err != nil {
		return err
	}

	if moodLog.Causes == "" {
		return &repositories.ValidationError{Code: "MISSING_CAUSES"}
	}

	return s.repo.CreateMoodLog(moodLog)
}

func (s *moodLogsService) GetMoodLogs(userID uint, start, end, mood string) ([]entities.MoodLogEntity, error) {
	if userID == 0 {
		return nil, errors.New("user id is required")
	}
	var from, to time.Time
	var score int
	var err error
	if start != "" {
		if from, err = parseDate(start); err != nil {
			return nil, err
		}
	}
	if end != "" {
		if to, err = parseDate(end); err != nil {
			return nil, err
		}
		if to.Before(from) {
			return nil, &repositories.ValidationError{Code: "INVALID_DATE_RANGE"}
		}
	}
	if mood != "" {
		score, err = strconv.Atoi(mood)
		if err != nil || validateMood(score) != nil {
			return nil, &repositories.ValidationError{Code: "INVALID_MOOD"}
		}
	}
	if !from.IsZero() && from.Equal(to) && score == 0 {
		return s.repo.FindMoodLogsByDate(userID, from)
	}
	return s.repo.FindMoodLogs(userID, from, to, score)
}

func (s *moodLogsService) UpdateMoodLog(moodLog *entities.MoodLogEntity, writeNote bool) error {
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
		return &repositories.ValidationError{Code: "MISSING_CAUSES"}
	}

	return s.repo.UpdateMoodLog(moodLog, writeNote)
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
		return &repositories.ValidationError{Code: "INVALID_MOOD"}
	}

	return nil
}
