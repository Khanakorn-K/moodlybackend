package routes

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"moodly/config/initializers"
	"moodly/internal/domain/entities"
	"moodly/utils"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestJournalAPI(t *testing.T) {
	t.Setenv("JWT_SECRET", "journal-test")
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	sqlDB.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&entities.UserEntity{}, &entities.MoodLogEntity{}, &entities.CustomCauseEntity{}, &entities.StreakEntity{}); err != nil {
		t.Fatal(err)
	}
	original := initializers.DB
	initializers.DB = db
	defer func() { initializers.DB = original }()
	r := gin.New()
	RegisterRoutes(r)
	userID := uint(1)
	call := func(method, path, body string, status int) map[string]any {
		t.Helper()
		token, err := utils.GenerateJWT(userID, "journal@example.org")
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if userID != 0 {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, status, w.Body.String())
		}
		var result map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if result["status"] != float64(status) || result["code"] != float64(status) || len(result) != 3 {
			t.Fatalf("bad response: %v", result)
		}
		return result
	}
	const create = "/api/mood-logs/create-mood-log"
	const list = "/mood-logs/get-mood-logs"
	const update = "/api/mood-logs/update-mood-log/1"
	call("POST", create, `{"mood":4,"causes":[3]}`, 400)
	call("POST", "/mood-logs/create-mood-log", `{"mood":4,"causes":["study, work"],"note":"keep","createdAt":"2024-03-31T17:00:00Z"}`, 201)
	call("POST", "/mood-logs/create-mood-log", `{"mood":2,"causes":"home","createdAt":"2024-03-31T16:59:59Z"}`, 201)
	for query, want := range map[string]int{"": 2, "?date=2024-04-01": 1, "?mood=5": 0, "?startDate=2024-03-31&endDate=2024-04-01&mood=4": 1} {
		rows := call("GET", list+query, "", 200)["data"].(map[string]any)["data"].([]any)
		if len(rows) != want {
			t.Fatalf("%s: got %d rows", query, len(rows))
		}
	}
	call("GET", list+"?startDate=2024-04-02&endDate=2024-04-01", "", 400)
	call("GET", list+"?mood=6", "", 400)
	summary := call("GET", "/overview/get-overview?startDate=2024-04-01&endDate=2024-04-01", "", 200)["data"].(map[string]any)
	if summary["totalLogs"] != float64(1) || len(summary["causeSummaries"].([]any)) != 1 {
		t.Fatal(summary)
	}
	monthly := call("GET", "/overview/get-monthly-average-mood?month=2024-04", "", 200)["data"].(map[string]any)
	insight := call("GET", "/insights/get-insights?selectedDate=2024-04-01", "", 200)["data"].(map[string]any)
	for _, v := range []map[string]any{summary, monthly, insight} {
		if v["averageMood"] != float64(4) {
			t.Fatal(v)
		}
	}
	patched := call("PUT", update, `{"mood":5,"causes":"work"}`, 200)["data"].(map[string]any)
	if patched["note"] != "keep" || strings.HasPrefix(patched["createdAt"].(string), "0001") || strings.HasPrefix(patched["updatedAt"].(string), "0001") {
		t.Fatal(patched)
	}
	cleared := call("PATCH", update, `{"mood":5,"causes":"work","note":""}`, 200)["data"].(map[string]any)
	if cleared["note"] != "" {
		t.Fatal(cleared)
	}
	call("DELETE", "/mood-logs/delete-mood-log/1", "", 200)
	const causes = "/api/custom-causes/create-custom-cause"
	const rename = "/api/custom-causes/update-custom-cause/1"
	const remove = "/api/custom-causes/delete-custom-cause/1"
	expectError := func(v map[string]any, code string) {
		t.Helper()
		if v["data"].(map[string]any)["error"] != code {
			t.Fatalf("want %s, got %v", code, v)
		}
	}
	userID = 0
	expectError(call("GET", list, "", 401), "UNAUTHORIZED")
	userID = 1
	expectError(call("GET", "/api/overview/get-overview", "", 400), "DATE_RANGE_REQUIRED")
	expectError(call("GET", "/api/overview/get-monthly-average-mood?month=2024-13", "", 400), "INVALID_MONTH_FORMAT")
	expectError(call("GET", "/api/insights/get-insights?selectedDate=invalid", "", 400), "INVALID_DATE_FORMAT")
	expectError(call("POST", causes, `{"name":" "}`, 400), "MISSING_NAME")
	call("POST", causes, `{"name":"reading"}`, 201)
	expectError(call("POST", causes, `{"name":"reading"}`, 400), "ALREADY_EXISTS")
	call("POST", causes, `{"name":"other"}`, 201)
	expectError(call("PATCH", rename, `{"name":"other"}`, 400), "ALREADY_EXISTS")
	const example = `{"mood":3,"causes":["reading","family"],"createdAt":"2024-04-02T08:00:00+07:00"}`
	userID = 2
	call("POST", causes, `{"name":"reading"}`, 201)
	call("POST", create, example, 201)
	expectError(call("DELETE", remove, "", 404), "NOT_FOUND")
	expectError(call("PATCH", rename, `{"name":"unauthorized"}`, 404), "NOT_FOUND")
	userID = 1
	call("POST", create, example, 201)
	call("POST", create, `{"mood":3,"causes":["reading time"],"createdAt":"2024-04-02T09:00:00+07:00"}`, 201)
	var streak entities.StreakEntity
	if err := db.First(&streak, 1).Error; err != nil || streak.CurrentStreak != 2 || streak.LongestStreak != 2 {
		t.Fatal(streak, err)
	}

	cause := call("PATCH", "/custom-causes/update-custom-cause/1", `{"name":"study"}`, 200)["data"].(map[string]any)
	if cause["name"] != "study" || strings.HasPrefix(cause["createdAt"].(string), "0001") {
		t.Fatal(cause)
	}
	call("GET", "/custom-causes/get-custom-causes", "", 200)
	read := func() []any {
		page := call("GET", "/api/mood-logs/get-mood-logs?mood=3", "", 200)["data"].(map[string]any)
		rows := page["data"].([]any)
		if page["total"] != float64(len(rows)) || page["page"] != float64(1) {
			t.Fatal(page)
		}
		return rows
	}
	rows := read()
	names := rows[1].(map[string]any)["causes"].([]any)
	if names[0] != "study" || names[1] != "family" || rows[1].(map[string]any)["userId"] != "1" {
		t.Fatal(rows)
	}
	call("DELETE", remove, "", 200)
	if rows = read(); len(rows) != 1 || rows[0].(map[string]any)["causes"].([]any)[0] != "reading time" {
		t.Fatal(rows)
	}
	userID = 2
	if rows = read(); len(rows) != 1 || rows[0].(map[string]any)["causes"].([]any)[0] != "reading" {
		t.Fatal(rows)
	}
	call("POST", create, `{"mood":1,"causes":[],"createdAt":"2024-04-05T08:00:00+07:00"}`, 201)
	local := call("POST", create, `{"mood":2,"createdAt":"2024-04-05T23:59:00Z"}`, 201)["data"].(map[string]any)
	if !strings.HasPrefix(local["createdAt"].(string), "2024-04-05T23:59") || local["note"] != nil || len(local["causes"].([]any)) != 0 {
		t.Fatal(local)
	}
	var second entities.StreakEntity
	if err := db.First(&second, 2).Error; err != nil || second.CurrentStreak != 1 {
		t.Fatal(second, err)
	}
}
