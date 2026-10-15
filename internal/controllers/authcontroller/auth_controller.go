package authcontroller

import (
	"moodly/internal/domain/entities"
	"moodly/internal/services"
	"net/http"

	"github.com/gin-gonic/gin"
)

type AuthController struct {
	service services.AuthServiceInterface
}

func NewAuthController(service services.AuthServiceInterface) *AuthController {
	return &AuthController{service: service}
}

// HandleRegister godoc
//
// @Summary Register
// @Description Register user account
// @Tags Auth
// @Accept json
// @Produce json
// @Param request body RegisterRequest true "Register Request"
// @Success 201 {object} map[string]interface{}
// @Router /auth/register [post]
func (ac *AuthController) HandleRegister(c *gin.Context) {
	var req RegisterRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"message": err.Error(),
		})
		return
	}

	user := entities.UserEntity{
		Name:     req.Name,
		Email:    req.Email,
		Password: &req.Password,
	}

	if err := ac.service.CreateUser(&user); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "user created",
		"user": UserResponse{
			ID:    user.ID,
			Name:  user.Name,
			Email: user.Email,
		},
	})
}

// HandleLogin godoc
//
// @Summary Login User
// @Description Login user account
// @Tags Auth
// @Accept json
// @Produce json
// @Param request body LoginRequest true "Login Request"
// @Success 200 {object} map[string]interface{}
// @Router /auth/login [post]
func (ac *AuthController) HandleLogin(c *gin.Context) {
	var req LoginRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"message": err.Error(),
		})
		return
	}

	token, err := ac.service.Login(req.Email, req.Password)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "login success",
		"token":   token,
	})
}

// HandleOAuthGoogleLogin godoc
//
// @Summary Login User OAuth
// @Description Login user account with Google OAuth
// @Tags Auth
// @Accept json
// @Produce json
// @Param request body OAuthGoogleLoginRequest true "OAuth Google Login Request"
// @Success 200 {object} map[string]interface{}
// @Router /auth/oauth/google [post]
func (ac *AuthController) HandleOAuthGoogleLogin(c *gin.Context) {
	var req OAuthGoogleLoginRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success":    false,
			"statusCode": http.StatusBadRequest,
			"data":       nil,
			"error": gin.H{
				"code":    "INVALID_REQUEST_BODY",
				"message": err.Error(),
			},
		})
		return
	}

	token, user, err := ac.service.LoginWithOAuthGoogle(
		req.Email,
		req.Name,
		req.Provider,
		req.ProviderAccountID,
	)

	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{
			"success":    false,
			"statusCode": http.StatusUnauthorized,
			"data":       nil,
			"error": gin.H{
				"code":    "GOOGLE_LOGIN_FAILED",
				"message": err.Error(),
			},
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success":    true,
		"statusCode": http.StatusOK,
		"data": gin.H{
			"token": token,
			"user": UserResponse{
				ID:    user.ID,
				Name:  user.Name,
				Email: user.Email,
			},
		},
	})
}
