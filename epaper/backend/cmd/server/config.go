package main

import (
	"os"
	"strings"

	"github.com/joho/godotenv"
)

// settings is how this e-paper runs, read from its environment. A .env in
// the e-paper's folder, then the project's, is read first; what the
// environment already has stands.
type settings struct {
	Port        string // PORT: the port it listens on (8080)
	DatabaseURL string // DATABASE_URL: the Postgres its tables are kept in
	ImageDir    string // IMAGE_STORAGE_DIR: its photos, made smaller, under <dir>/epaper
	PortalURL   string // PORTAL_URL: the news portal its "Home" and story links go to

	DS       bool   // DS_EPAPER=true: the Daily Star edition, made from thedailystar.net
	AIEditor bool   // DS_AI_EDITOR (not "false"): the edition's AI night editor
	Mirror   string // EN_MIRROR: the hosted site whose e-paper this copies (not with DS_EPAPER)

	Paywall bool   // EPAPER_PAYWALL=true: only signed-in subscribers read it
	Payment string // EPAPER_PAYMENT: "test" takes a plan with no money

	GoogleID, GoogleSecret     string // GOOGLE_CLIENT_ID, GOOGLE_CLIENT_SECRET: "Login with Google"
	FacebookID, FacebookSecret string // FACEBOOK_APP_ID, FACEBOOK_APP_SECRET: "Login with Facebook"
	// SMTP_*: the email that sends a forgotten password's link (else the
	// link is written in the log).
	SMTPHost, SMTPPort, SMTPUser, SMTPPass, SMTPFrom string
}

func load() settings {
	_ = godotenv.Load(".env")    // the e-paper's own
	_ = godotenv.Load("../.env") // the project's, when run from epaper/
	s := settings{
		Port: env("PORT", "8080"),
		// The local copy's database (docker compose: localhost:5433).
		DatabaseURL: env("DATABASE_URL", "postgres://postgres:postgres@localhost:5433/bangla_news?sslmode=disable"),
		ImageDir:    env("IMAGE_STORAGE_DIR", "./data/images"),
		PortalURL:   strings.TrimRight(env("PORTAL_URL", "http://localhost:8082"), "/"),

		DS:       isTrue("DS_EPAPER"),
		AIEditor: !strings.EqualFold(env("DS_AI_EDITOR", ""), "false"),
		Mirror:   strings.TrimRight(env("EN_MIRROR", ""), "/"),

		Paywall: isTrue("EPAPER_PAYWALL"),
		Payment: strings.ToLower(env("EPAPER_PAYMENT", "")),

		GoogleID: env("GOOGLE_CLIENT_ID", ""), GoogleSecret: env("GOOGLE_CLIENT_SECRET", ""),
		FacebookID: env("FACEBOOK_APP_ID", ""), FacebookSecret: env("FACEBOOK_APP_SECRET", ""),
		SMTPHost: env("SMTP_HOST", ""), SMTPPort: env("SMTP_PORT", "587"), SMTPUser: env("SMTP_USER", ""),
		SMTPPass: os.Getenv("SMTP_PASS"), SMTPFrom: env("SMTP_FROM", ""),
	}
	// The Daily Star edition replaces both a copy of the hosted site's
	// e-paper and the copy's own.
	if s.DS {
		s.Mirror = ""
	}
	return s
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func isTrue(key string) bool { return strings.EqualFold(env(key, ""), "true") }
