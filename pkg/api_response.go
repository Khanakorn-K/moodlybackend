package pkg

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"moodly/internal/domain/repositories"
)

type APIResponse struct {
	Status int `json:"status"`
	Data   any `json:"data"`
	Code   int `json:"code"`
}

func CreateAPIResponse(c *gin.Context, status int, data any) {
	c.JSON(status, APIResponse{Status: status, Data: data, Code: status})
}

func CreateAPIErrorResponse(c *gin.Context, status int, code string) {
	c.Abort()
	CreateAPIResponse(c, status, gin.H{"error": code})
}

func JournalError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		CreateAPIErrorResponse(c, http.StatusNotFound, "NOT_FOUND")
	case errors.Is(err, repositories.ErrDuplicateCause):
		CreateAPIErrorResponse(c, http.StatusBadRequest, "ALREADY_EXISTS")
	default:
		var invalid *repositories.ValidationError
		if errors.As(err, &invalid) {
			CreateAPIErrorResponse(c, http.StatusBadRequest, invalid.Code)
			return
		}
		_ = c.Error(err)
		CreateAPIErrorResponse(c, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR")
	}
}
