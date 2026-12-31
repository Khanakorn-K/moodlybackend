package routes

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"moodly/config/initializers"
	"moodly/internal/domain/entities"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestPasswordAuthentication(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-only")
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	if err := db.AutoMigrate(&entities.UserEntity{}); err != nil {
		t.Fatal(err)
	}
	original := initializers.DB
	initializers.DB = db
	defer func() { initializers.DB = original }()
	r := gin.New()
	registerAuthRoutes(r)
	post := func(path, body string, status int) string {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s: got %d, want %d", path, w.Code, status)
		}
		return w.Body.String()
	}
	const body = `{"name":"Test","email":"test@example.org","password":"test-only"}`
	post("/auth/oauth/google", "{}", 404)
	post("/auth/register", body, 201)
	post("/auth/register", body, 400)
	post("/auth/login", strings.Replace(body, "test-only", "wrong", 1), 401)
	result := post("/auth/login", body, 200)
	var response struct {
		Token string
		User  struct {
			ID    uint
			Email string
		}
	}
	if err := json.Unmarshal([]byte(result), &response); err != nil || response.Token == "" || response.User.ID == 0 || response.User.Email != "test@example.org" || strings.Contains(result, "password") {
		t.Fatal("invalid login response")
	}
	if err := db.Create(&entities.UserEntity{Name: "Legacy", Email: "legacy@example.org"}).Error; err != nil {
		t.Fatal(err)
	}
	legacy := strings.Replace(body, "test@", "legacy@", 1)
	post("/auth/login", legacy, 401)
	post("/auth/register", legacy, 400)
}
