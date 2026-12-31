package moodlogscontroller

import (
	"moodly/internal/domain/entities"
	"moodly/internal/services"
	"moodly/pkg"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type MoodLogsController struct {
	service services.MoodLogsServiceInterface
}

func NewMoodLogsController(service services.MoodLogsServiceInterface) *MoodLogsController {
	return &MoodLogsController{service: service}
}

// HandleCreateMoodLog godoc
//
// @Summary Create Mood Log
// @Description Create Mood Log
// @Tags Moodlog
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body MoodlogsCreateRequest true "MoodlogsCreate Request"
// @Success 201 {object} pkg.APIResponse
// @Failure 400 {object} pkg.APIResponse
// @Failure 401 {object} pkg.APIResponse
// @Router /mood-logs/create-mood-log [post]
func (mc *MoodLogsController) CreateMoodLog(c *gin.Context) {
	userID, ok := pkg.GetUserIDFromContext(c)
	if !ok {
		pkg.CreateAPIErrorResponse(c, http.StatusUnauthorized, "UNAUTHORIZED")
		return
	}

	var req MoodlogsCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		pkg.CreateAPIErrorResponse(c, 400, "INVALID_REQUEST_BODY")
		return
	}

	moodLog := entities.MoodLogEntity{
		UserID: userID,
		Mood:   req.Mood,
		Causes: string(req.Causes),
	}

	if moodLog.Causes == "" {
		moodLog.Causes = "[]"
	}
	moodLog.Note = req.Note
	if req.CreatedAt != nil {
		created := *req.CreatedAt
		// The Next.js client serializes local clock readings with a Z suffix.
		if strings.HasPrefix(c.FullPath(), "/api/") {
			created = time.Date(created.Year(), created.Month(), created.Day(), created.Hour(), created.Minute(), created.Second(), created.Nanosecond(), services.JournalZone)
		}
		if req.CreatedAt.IsZero() || created.After(time.Now()) {
			pkg.CreateAPIErrorResponse(c, 400, "INVALID_DATE_FORMAT")
			return
		}
		moodLog.CreatedAt = created.In(services.JournalZone)
	}
	if err := mc.service.CreateMoodLog(&moodLog); err != nil {
		pkg.JournalError(c, err)
		return
	}

	pkg.CreateAPIResponse(c, http.StatusCreated, moodResponse(moodLog))
}

// GetMoodLogsByDate godoc
//
// @Summary Get Mood Logs By Date
// @Description Get user's mood logs by date
// @Tags Moodlog
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param startDate query string false "First day (YYYY-MM-DD)"
// @Param endDate query string false "Last day (YYYY-MM-DD)"
// @Param mood query int false "Mood 1-5"
// @Param date query string false "Date (YYYY-MM-DD)"
// @Success 200 {object} pkg.APIResponse
// @Failure 400 {object} pkg.APIResponse
// @Failure 401 {object} pkg.APIResponse
// @Router /mood-logs/get-mood-logs [get]
func (mc *MoodLogsController) GetMoodLogsByDate(c *gin.Context) {
	userID, ok := pkg.GetUserIDFromContext(c)
	if !ok {
		pkg.CreateAPIErrorResponse(c, http.StatusUnauthorized, "UNAUTHORIZED")
		return
	}

	start, end := c.Query("startDate"), c.Query("endDate")
	if day := c.Query("date"); day != "" {
		start, end = day, day
	}
	moodLogs, err := mc.service.GetMoodLogs(userID, start, end, c.Query("mood"))
	if err != nil {
		pkg.JournalError(c, err)
		return
	}

	rows := make([]MoodResponse, 0, len(moodLogs))
	for _, row := range moodLogs {
		rows = append(rows, moodResponse(row))
	}
	pkg.CreateAPIResponse(c, http.StatusOK, gin.H{"data": rows, "total": len(rows), "page": 1})
}

// UpdateMoodLog godoc
//
// @Summary Update Mood Log
// @Description Update an existing mood log
// @Tags Moodlog
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "Mood Log ID"
// @Param request body MoodlogsCreateRequest true "Update Mood Log Request"
// @Success 200 {object} pkg.APIResponse
// @Failure 400 {object} pkg.APIResponse
// @Failure 401 {object} pkg.APIResponse
// @Router /mood-logs/update-mood-log/{id} [patch]
// @Router /mood-logs/update-mood-log/{id} [put]
func (mc *MoodLogsController) UpdateMoodLog(c *gin.Context) {
	userID, ok := pkg.GetUserIDFromContext(c)
	if !ok {
		pkg.CreateAPIErrorResponse(c, http.StatusUnauthorized, "UNAUTHORIZED")
		return
	}

	id, err := strconv.ParseUint(c.Param("id"), 10, 0)
	if err != nil || id == 0 {
		pkg.CreateAPIErrorResponse(c, http.StatusNotFound, "NOT_FOUND")
		return
	}

	var req MoodlogsCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		pkg.CreateAPIErrorResponse(c, 400, "INVALID_REQUEST_BODY")
		return
	}

	moodLog := entities.MoodLogEntity{
		ID:     uint(id),
		UserID: uint(userID),
		Mood:   req.Mood,
		Causes: string(req.Causes),
	}

	if moodLog.Causes == "" {
		moodLog.Causes = "[]"
	}
	moodLog.Note = req.Note
	if err := mc.service.UpdateMoodLog(&moodLog, req.noteProvided); err != nil {
		pkg.JournalError(c, err)
		return
	}

	pkg.CreateAPIResponse(c, http.StatusOK, moodResponse(moodLog))
}

// DeleteMoodLog godoc
//
// @Summary Delete Mood Log
// @Description Delete a mood log
// @Tags Moodlog
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "Mood Log ID"
// @Success 200 {object} pkg.APIResponse
// @Failure 400 {object} pkg.APIResponse
// @Failure 401 {object} pkg.APIResponse
// @Router /mood-logs/delete-mood-log/{id} [delete]
func (mc *MoodLogsController) DeleteMoodLog(c *gin.Context) {
	userID, ok := pkg.GetUserIDFromContext(c)
	if !ok {
		pkg.CreateAPIErrorResponse(c, http.StatusUnauthorized, "UNAUTHORIZED")
		return
	}

	id, err := strconv.ParseUint(c.Param("id"), 10, 0)
	if err != nil || id == 0 {
		pkg.CreateAPIErrorResponse(c, http.StatusNotFound, "NOT_FOUND")
		return
	}

	if err := mc.service.DeleteMoodLog(uint(id), userID); err != nil {
		pkg.JournalError(c, err)
		return
	}

	pkg.CreateAPIResponse(c, http.StatusOK, gin.H{"success": true})
}
