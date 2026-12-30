package routes

import (
	"moodly/config/initializers"
	"moodly/internal/controllers/authcontroller"
	"moodly/internal/controllers/customercontroller"
	"moodly/internal/controllers/insightcontroller"
	"moodly/internal/controllers/moodlogscontroller"
	"moodly/internal/controllers/overviewcontroller"
	"moodly/internal/middlewares"
	"moodly/internal/repositoriesImpl"
	"moodly/internal/services"
	"os"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

func RegisterRoutes(r *gin.Engine) {
	secret := os.Getenv("JWT_SECRET")

	r.GET(
		"/swagger/*any",
		ginSwagger.WrapHandler(swaggerFiles.Handler),
	)
	registerAuthRoutes(r)
	registerMoodLogsRoutes(r, secret)
	registerCustomCauseRoutes(r, secret)
	registerInsightRoutes(r, secret)
	registerOverviewRoutes(r, secret)
}

func registerAuthRoutes(r *gin.Engine) {
	authRepo := repositoriesImpl.NewAuthRepositoryImpl(initializers.DB, initializers.RedisClient)
	authService := services.NewAuthService(authRepo)
	authController := authcontroller.NewAuthController(authService)

	auth := r.Group("/auth")

	auth.POST("/register", authController.HandleRegister)
	auth.POST("/login", authController.HandleLogin)

	// สำหรับ NextAuth ส่ง profile จาก Google มาให้ backend
	auth.POST("/oauth/google", authController.HandleOAuthGoogleLogin)
}

func registerMoodLogsRoutes(r *gin.Engine, secret string) {
	moodLogsRepo := repositoriesImpl.NewMoodLogsRepository(initializers.DB, initializers.RedisClient)
	moodLogsService := services.NewMoodLogsService(moodLogsRepo)
	moodLogsController := moodlogscontroller.NewMoodLogsController(moodLogsService)

	mood := r.Group("/mood-logs")
	mood.Use(middlewares.AuthMiddleware(secret))

	mood.POST("/create-mood-log", moodLogsController.CreateMoodLog)
	mood.GET("/get-mood-logs", moodLogsController.GetMoodLogsByDate)
	mood.PATCH("/update-mood-log/:id", moodLogsController.UpdateMoodLog)
	mood.DELETE("/delete-mood-log/:id", moodLogsController.DeleteMoodLog)
}

func registerCustomCauseRoutes(r *gin.Engine, secret string) {
	customCauseRepo := repositoriesImpl.NewCustomCauseRepositoryImpl(initializers.DB, initializers.RedisClient)
	customCauseService := services.NewCustomCauseService(customCauseRepo)
	customCauseController := customercontroller.NewCustomCauseController(customCauseService)

	cause := r.Group("/custom-causes")
	cause.Use(middlewares.AuthMiddleware(secret))

	cause.POST("/create-custom-cause", customCauseController.CreateCause)
	cause.GET("/get-custom-causes", customCauseController.GetCauses)
	cause.PATCH("/update-custom-cause/:id", customCauseController.UpdateCause)
	cause.DELETE("/delete-custom-cause/:id", customCauseController.DeleteCause)
}

func registerInsightRoutes(r *gin.Engine, secret string) {
	insightRepo := repositoriesImpl.NewInsightRepositoryImpl(initializers.DB, initializers.RedisClient)
	insightService := services.NewInsightService(insightRepo)
	insightController := insightcontroller.NewInsightController(insightService)

	insight := r.Group("/insights")
	insight.Use(middlewares.AuthMiddleware(secret))

	insight.GET("/get-insights", insightController.GetInsights)
}

func registerOverviewRoutes(r *gin.Engine, secret string) {
	overviewRepo := repositoriesImpl.NewOverviewRepositoryImpl(initializers.DB, initializers.RedisClient)
	overviewService := services.NewOverviewService(overviewRepo)
	overviewController := overviewcontroller.NewOverviewController(overviewService)

	overview := r.Group("/overview")
	overview.Use(middlewares.AuthMiddleware(secret))

	overview.GET("/get-monthly-average-mood", overviewController.GetMonthlyAverageMood)
	overview.GET("/get-overview", overviewController.GetOverview)
}
