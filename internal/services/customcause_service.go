package services

import (
	"errors"
	"moodly/internal/domain/entities"
	"moodly/internal/domain/repositories"
	"strings"
)

type CustomCauseServiceInterface interface {
	CreateCause(cause *entities.CustomCauseEntity) error
	GetCauses(userID uint) ([]entities.CustomCauseEntity, error)
	UpdateCause(cause *entities.CustomCauseEntity) error
	DeleteCause(id uint, userID uint) error
}

type customCauseService struct {
	repo repositories.CustomCauseRepositoryInterface
}

func NewCustomCauseService(repo repositories.CustomCauseRepositoryInterface) CustomCauseServiceInterface {
	return &customCauseService{repo: repo}
}

func (s *customCauseService) CreateCause(cause *entities.CustomCauseEntity) error {
	cause.Name = strings.TrimSpace(cause.Name)

	if cause.UserID == 0 {
		return errors.New("user id is required")
	}

	if cause.Name == "" {
		return &repositories.ValidationError{Code: "MISSING_NAME"}
	}

	return s.repo.Create(cause)
}

func (s *customCauseService) GetCauses(userID uint) ([]entities.CustomCauseEntity, error) {
	if userID == 0 {
		return nil, errors.New("user id is required")
	}

	causes, err := s.repo.FindByUserID(userID)
	if err != nil {
		return nil, err
	}
	if causes == nil {
		return []entities.CustomCauseEntity{}, nil
	}
	return *causes, nil
}

func (s *customCauseService) UpdateCause(cause *entities.CustomCauseEntity) error {
	cause.Name = strings.TrimSpace(cause.Name)

	if cause.ID == 0 {
		return errors.New("cause id is required")
	}

	if cause.UserID == 0 {
		return errors.New("user id is required")
	}

	if cause.Name == "" {
		return &repositories.ValidationError{Code: "MISSING_NAME"}
	}

	return s.repo.Update(cause)
}

func (s *customCauseService) DeleteCause(id uint, userID uint) error {
	if id == 0 {
		return errors.New("cause id is required")
	}

	if userID == 0 {
		return errors.New("user id is required")
	}

	return s.repo.Delete(id, userID)
}
