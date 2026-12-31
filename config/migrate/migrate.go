package main

import (
	"log"
	"moodly/config/initializers"
	"moodly/internal/domain/entities"
)

func init() {
	initializers.LoadEnvVariables()
	initializers.ConnectDB()
}

func main() {
	//ถ้ามีการเพิ่ม model หรือแก้ไข อย่าลืม migrate
	if err := initializers.DB.AutoMigrate(
		&entities.UserEntity{},
		&entities.MoodLogEntity{},
		&entities.CustomCauseEntity{},
		&entities.StreakEntity{},
	); err != nil {
		log.Fatal("migration failed: ", err)
	}
}
