package services

import (
	"errors"
	"moodly/internal/domain/entities"
	"moodly/internal/domain/repositories"
	"strings"
	"time"
)

var ErrInvalidDateFormat = &repositories.ValidationError{Code: "INVALID_DATE_FORMAT"}

type InsightServiceInterface interface {
	GetInsights(userID uint, selectedDate string) ([]entities.MoodLogEntity, error)
}

type insightService struct {
	repo repositories.InsightRepositoryInterface
}

func NewInsightService(repo repositories.InsightRepositoryInterface) InsightServiceInterface {
	return &insightService{repo: repo}
}

func (s *insightService) GetInsights(userID uint, selectedDate string) ([]entities.MoodLogEntity, error) {
	if userID == 0 {
		return nil, errors.New("user id is required")
	}

	selectedDate = strings.TrimSpace(selectedDate)

	var selectedDateFilter *time.Time

	if selectedDate != "" {
		parsedDate, err := parseDate(selectedDate)
		if err != nil {
			return nil, ErrInvalidDateFormat
		}

		selectedDateFilter = &parsedDate
	}

	return s.repo.FindInsightLogs(userID, selectedDateFilter)
}
