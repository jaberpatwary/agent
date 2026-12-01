// Command _epaperuser makes a reader account of the e-paper's sign-in panel
// (or sets its password), with access for some days, straight in the
// database: for staff, or a reader who paid by hand.
//
//	cd epaper
//	go run ./backend/cmd/epaperuser -login jaber -password <password> -days 3650
//
// or, in the e-paper's container:
//
//	docker compose exec epaper /app/epaperuser -login jaber -password <password> -days 3650
//
// The login is an email or a plain username. It reads DATABASE_URL (by
// default the local copy's database, localhost:5433).
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"epaper/backend/domain"
)

func main() {
	login := flag.String("login", "", "the email or username to sign in with")
	password := flag.String("password", "", "its password")
	name := flag.String("name", "", "the name shown (default: the login)")
	days := flag.Int("days", 365, "days of access to the e-paper from now (0: none)")
	flag.Parse()
	id := strings.ToLower(strings.TrimSpace(*login))
	if id == "" || *password == "" || len(*password) > 72 {
		flag.Usage()
		os.Exit(2)
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres:postgres@localhost:5433/bangla_news?sslmode=disable"
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	if err := db.AutoMigrate(&domain.Reader{}, &domain.Subscription{}); err != nil {
		log.Fatalf("tables: %v", err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(*password), 12)
	if err != nil {
		log.Fatal(err)
	}
	shown := strings.TrimSpace(*name)
	if shown == "" {
		shown = strings.TrimSpace(*login)
	}
	var r domain.Reader
	if db.Where("email = ?", id).First(&r).Error != nil {
		r = domain.Reader{ID: uuid.New(), Email: id, Name: shown, Password: string(hash)}
		if err := db.Create(&r).Error; err != nil {
			log.Fatalf("the account: %v", err)
		}
		fmt.Printf("account %q made\n", id)
	} else {
		db.Model(&r).Updates(map[string]any{"password": string(hash), "name": shown})
		fmt.Printf("account %q: password set\n", id)
	}
	if *days > 0 {
		now := time.Now()
		s := domain.Subscription{ID: uuid.New(), ReaderID: r.ID, Starts: now, Ends: now.AddDate(0, 0, *days), PaidVia: "staff"}
		if err := db.Create(&s).Error; err != nil {
			log.Fatalf("access: %v", err)
		}
		fmt.Printf("access to the e-paper until %s\n", s.Ends.Format("2 January 2006"))
	}
}
