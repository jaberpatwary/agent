package repository

import (
	"log"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"bangla-news-aggregator/bangla/backend/domain"
	"bangla-news-aggregator/shared/config"
	"bangla-news-aggregator/shared/database"
)

// Migrate makes the Bangla portal's tables in the shared database (or
// brings them up to date), and gives a new database its first admin user
// and a starter set of Bangladeshi RSS feeds.
func Migrate(db *gorm.DB, cfg *config.Config) error {
	if err := db.AutoMigrate(
		&domain.Article{},
		&domain.FeedSource{},
		&domain.AIUsage{},
		&domain.AdminUser{},
		&domain.AppSetting{},
		&domain.SeenSourceURL{},
		&domain.NewsJourney{},
		&domain.AgentRun{},
		&domain.AgentStep{},
		&domain.EditorFeedback{},
		&domain.ArticleVersion{},
		&domain.PopularStory{},
		&domain.StoredImage{},
	); err != nil {
		return err
	}
	// Keep repeated RSS entries for the same normalized headline and local
	// publication day out of the portal, including races across feed workers.
	if err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_articles_title_bd_date
		ON articles (
			lower(regexp_replace(trim(title), '[[:space:][:punct:]]+', ' ', 'g')),
			((published_at AT TIME ZONE 'Asia/Dhaka')::date)
		)
		WHERE title <> ''`).Error; err != nil {
		return err
	}
	seedAdmin(db, cfg)
	seedFeeds(db)
	return nil
}

// NewPostgresDB opens the database and makes the Bangla portal's tables
// (the one-off tools in bangla/tools use it).
func NewPostgresDB(cfg *config.Config) (*gorm.DB, error) {
	db, err := database.Open(cfg)
	if err != nil {
		return nil, err
	}
	if err := Migrate(db, cfg); err != nil {
		return nil, err
	}
	return db, nil
}

// OpenPostgresDB opens the database without making tables or seeding
// defaults: scheduled workers use it against a database already made.
func OpenPostgresDB(cfg *config.Config) (*gorm.DB, error) { return database.Open(cfg) }

func seedAdmin(db *gorm.DB, cfg *config.Config) {
	var count int64
	db.Model(&domain.AdminUser{}).Count(&count)
	if count > 0 {
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(cfg.AdminDefaultPass), bcrypt.DefaultCost)
	if err != nil {
		log.Printf("[seed] could not hash default admin password: %v", err)
		return
	}

	admin := domain.AdminUser{
		Username:     cfg.AdminDefaultUser,
		PasswordHash: string(hash),
	}
	if err := db.Create(&admin).Error; err != nil {
		log.Printf("[seed] could not create default admin user: %v", err)
		return
	}
	log.Printf("[seed] created default admin user %q — change this password immediately", cfg.AdminDefaultUser)
}

func seedFeeds(db *gorm.DB) {
	var count int64
	db.Model(&domain.FeedSource{}).Count(&count)
	if count > 0 {
		return
	}

	defaults := []domain.FeedSource{
		{Name: "Prothom Alo", URL: "https://www.prothomalo.com/feed", Category: "bangladesh", Active: true},
		{Name: "RisingBD", URL: "https://www.risingbd.com/rss", Category: "bangladesh", Active: true},
		{Name: "Techshohor", URL: "https://techshohor.com/feed", Category: "technology", Active: true},
		{Name: "BD24Live", URL: "https://www.bd24live.com/bangla/feed", Category: "bangladesh", Active: true},
		{Name: "BBC News বাংলা", URL: "https://feeds.bbci.co.uk/bengali/rss.xml", Category: "international", Active: true},
	}

	if err := db.Create(&defaults).Error; err != nil {
		log.Printf("[seed] could not seed default feed sources: %v", err)
		return
	}
	log.Printf("[seed] seeded %d default RSS feed sources — verify their real feed URLs", len(defaults))
}
