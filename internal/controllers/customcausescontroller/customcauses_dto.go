package customcausescontroller

import (
	"moodly/internal/domain/entities"
	"time"
)

type CreateCustomCausesRequest struct {
	Name      string     `json:"name"`
	CreatedAt *time.Time `json:"createdAt"`
}
type CauseResponse struct {
	ID        uint      `json:"id,string"`
	UserID    uint      `json:"userId,string"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
}

func causeResponse(row entities.CustomCauseEntity) CauseResponse {
	return CauseResponse{ID: row.ID, UserID: row.UserID, Name: row.Name, CreatedAt: row.CreatedAt}
}
