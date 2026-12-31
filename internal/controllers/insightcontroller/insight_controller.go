package insightcontroller

import (
	"moodly/internal/services"
	"moodly/pkg"
	"moodly/utils"
	"net/http"

	"github.com/gin-gonic/gin"
)

type InsightController struct {
	service services.InsightServiceInterface
}

func NewInsightController(service services.InsightServiceInterface) *InsightController {
	return &InsightController{service: service}
}

// GetInsights godoc
//
// @Summary Get Insights
// @Description Get mood insights for the selected date
// @Tags Insight
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param selectedDate query string false "Selected Date (YYYY-MM-DD)"
// @Success 200 {object} pkg.APIResponse{data=InsightResultResponse}
// @Failure 400 {object} pkg.APIResponse
// @Failure 401 {object} pkg.APIResponse
// @Failure 500 {object} pkg.APIResponse
// @Router /insights/get-insights [get]
func (ic *InsightController) GetInsights(c *gin.Context) {
	userID, ok := pkg.GetUserIDFromContext(c)
	if !ok {
		pkg.CreateAPIErrorResponse(c, 401, "UNAUTHORIZED")
		return
	}
	result, err := ic.service.GetInsights(userID, c.Query("selectedDate"))
	if err != nil {
		pkg.JournalError(c, err)
		return
	}
	mapperResult := &InsightResultResponse{
		TotalLogs:        len(result),
		AverageMood:      utils.CalculateAverageMood(result),
		MoodDistribution: utils.CalculateMoodDistributionRecord(result),
		CausesAnalysis:   utils.CalculateCauseAnalysis(result),
	}
	pkg.CreateAPIResponse(c, http.StatusOK, mapperResult)
}
