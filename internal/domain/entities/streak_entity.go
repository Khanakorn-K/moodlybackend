package entities

type StreakEntity struct {
	UserID        uint `gorm:"primaryKey;autoIncrement:false"`
	CurrentStreak int
	LongestStreak int
	LastLogDate   string
}
