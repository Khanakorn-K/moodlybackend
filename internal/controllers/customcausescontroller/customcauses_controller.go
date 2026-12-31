package customcausescontroller

import (
	"moodly/internal/domain/entities"
	"moodly/internal/services"
	"moodly/pkg"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

type CustomCauseController struct {
	service services.CustomCauseServiceInterface
}

func NewCustomCauseController(service services.CustomCauseServiceInterface) *CustomCauseController {
	return &CustomCauseController{service: service}
}

// CreateCause godoc
//
// @Summary Create Custom Cause
// @Description Create a new custom cause for the authenticated user
// @Tags Custom Cause
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body CreateCustomCausesRequest true "Create Custom Cause Request"
// @Success 201 {object} pkg.APIResponse
// @Failure 400 {object} pkg.APIResponse
// @Failure 401 {object} pkg.APIResponse
// @Router /custom-causes/create-custom-cause [post]
func (cc *CustomCauseController) CreateCause(c *gin.Context) {
	userID, ok := pkg.GetUserIDFromContext(c)
	if !ok {
		pkg.CreateAPIErrorResponse(c, http.StatusUnauthorized, "UNAUTHORIZED")
		return
	}

	var req CreateCustomCausesRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		pkg.CreateAPIErrorResponse(c, 400, "INVALID_REQUEST_BODY")
		return
	}

	customcauses := entities.CustomCauseEntity{
		UserID: userID,
		Name:   req.Name,
	}

	if req.CreatedAt != nil {
		customcauses.CreatedAt = *req.CreatedAt
	}
	if err := cc.service.CreateCause(&customcauses); err != nil {
		pkg.JournalError(c, err)
		return
	}

	pkg.CreateAPIResponse(c, http.StatusCreated, causeResponse(customcauses))
}

// GetCauses godoc
//
// @Summary Get Custom Causes
// @Description Get all custom causes for the authenticated user
// @Tags Custom Cause
// @Accept json
// @Produce json
// @Security BearerAuth
// @Success 200 {object} pkg.APIResponse
// @Failure 400 {object} pkg.APIResponse
// @Failure 401 {object} pkg.APIResponse
// @Router /custom-causes/get-custom-causes [get]
func (cc *CustomCauseController) GetCauses(c *gin.Context) {
	userID, ok := pkg.GetUserIDFromContext(c)
	if !ok {
		pkg.CreateAPIErrorResponse(c, http.StatusUnauthorized, "UNAUTHORIZED")
		return
	}

	causes, err := cc.service.GetCauses(userID)
	if err != nil {
		pkg.JournalError(c, err)
		return
	}

	rows := make([]CauseResponse, 0, len(causes))
	for _, row := range causes {
		rows = append(rows, causeResponse(row))
	}
	pkg.CreateAPIResponse(c, http.StatusOK, rows)
}

// UpdateCause godoc
//
// @Summary Update Custom Cause
// @Description Update a custom cause by ID
// @Tags Custom Cause
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "Cause ID"
// @Param request body CreateCustomCausesRequest true "Update Custom Cause Request"
// @Success 200 {object} pkg.APIResponse
// @Failure 400 {object} pkg.APIResponse
// @Failure 401 {object} pkg.APIResponse
// @Router /custom-causes/update-custom-cause/{id} [patch]
func (cc *CustomCauseController) UpdateCause(c *gin.Context) {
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

	var req CreateCustomCausesRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		pkg.CreateAPIErrorResponse(c, 400, "INVALID_REQUEST_BODY")
		return
	}

	cause := entities.CustomCauseEntity{
		ID:     uint(id),
		UserID: userID,
		Name:   req.Name,
	}

	if err := cc.service.UpdateCause(&cause); err != nil {
		pkg.JournalError(c, err)
		return
	}

	pkg.CreateAPIResponse(c, http.StatusOK, causeResponse(cause))
}

// DeleteCause godoc
//
// @Summary Delete Custom Cause
// @Description Delete the cause and all matching mood logs for the authenticated user
// @Tags Custom Cause
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "Cause ID"
// @Success 200 {object} pkg.APIResponse
// @Failure 400 {object} pkg.APIResponse
// @Failure 401 {object} pkg.APIResponse
// @Router /custom-causes/delete-custom-cause/{id} [delete]
func (cc *CustomCauseController) DeleteCause(c *gin.Context) {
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

	if err := cc.service.DeleteCause(uint(id), userID); err != nil {
		pkg.JournalError(c, err)
		return
	}

	pkg.CreateAPIResponse(c, http.StatusOK, gin.H{"message": "ลบสาเหตุและประวัติที่เกี่ยวข้องเรียบร้อย"})
}
