package moodlogscontroller

import (
	"encoding/json"
	"errors"
	"moodly/internal/domain/entities"
	"moodly/utils"
	"strings"
	"time"
)

// CauseList accepts existing text values and stores lists as JSON so a name can include commas.
type CauseList string

func (v *CauseList) UnmarshalJSON(raw []byte) error {
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		*v = CauseList(strings.TrimSpace(text))
		return nil
	}
	var names []string
	if err := json.Unmarshal(raw, &names); err != nil {
		return errors.New("causes must be a name or a list of names")
	}
	for i, name := range names {
		names[i] = strings.TrimSpace(name)
		if names[i] == "" {
			return errors.New("cause name is required")
		}
	}
	data, err := json.Marshal(names)
	if err != nil {
		return err
	}
	*v = CauseList(data)
	return nil
}

type MoodlogsCreateRequest struct {
	noteProvided bool
	Mood         int        `json:"mood" binding:"required,min=1,max=5"`
	CreatedAt    *time.Time `json:"createdAt"`
	Note         *string    `json:"note"`
	// A cause name or an array of names.
	Causes CauseList `json:"causes" swaggertype:"array,string"`
}

// Track explicit null separately from a missing note on updates.
func (r *MoodlogsCreateRequest) UnmarshalJSON(data []byte) error {
	type request MoodlogsCreateRequest
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	_, r.noteProvided = fields["note"]
	return json.Unmarshal(data, (*request)(r))
}

type MoodResponse struct {
	ID        uint      `json:"id,string"`
	UserID    uint      `json:"userId,string"`
	Mood      int       `json:"mood"`
	Note      *string   `json:"note"`
	Causes    []string  `json:"causes"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func moodResponse(row entities.MoodLogEntity) MoodResponse {
	return MoodResponse{
		ID: row.ID, UserID: row.UserID, Mood: row.Mood, Note: row.Note,
		Causes:    utils.ParseCauses(row.Causes),
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}
