package initializers

import (
	"fmt"
	"log"

	"gorm.io/driver/sqlite"
	// "gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var DB *gorm.DB

func ConnectDB() {
	// dsn := os.Getenv("DATABASE_URL")
	// db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	db, err := gorm.Open(sqlite.Open("gorm.db"), &gorm.Config{})
	if err != nil {
		log.Fatal("failed to connect database:", err)
	}

	DB = db

	fmt.Println("database connected")
}
