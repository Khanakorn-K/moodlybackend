package middlewares

import (
	"moodly/pkg"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

type AuthClaims struct {
	UserID uint `json:"user_id"`
	jwt.RegisteredClaims
}

func AuthMiddleware(jwtSecret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if jwtSecret == "" || authHeader == "" {
			pkg.CreateAPIErrorResponse(c, http.StatusUnauthorized, "UNAUTHORIZED")
			return
		}

		parts := strings.Split(authHeader, " ")
		if len(parts) != 2 || parts[0] != "Bearer" {
			pkg.CreateAPIErrorResponse(c, http.StatusUnauthorized, "UNAUTHORIZED")
			return
		}

		tokenString := parts[1]
		claims := &AuthClaims{}

		token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
			return []byte(jwtSecret), nil
		}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))

		if err != nil || !token.Valid {
			pkg.CreateAPIErrorResponse(c, http.StatusUnauthorized, "UNAUTHORIZED")
			return
		}

		if claims.UserID == 0 {
			pkg.CreateAPIErrorResponse(c, http.StatusUnauthorized, "UNAUTHORIZED")
			return
		}

		c.Set("user_id", claims.UserID)
		c.Next()
	}
}
