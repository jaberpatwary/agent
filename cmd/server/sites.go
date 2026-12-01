package main

import (
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	enhandler "bangla-news-aggregator/english/backend/handler"
	enrepo "bangla-news-aggregator/english/backend/repository"
	enusecase "bangla-news-aggregator/english/backend/usecase"
	"bangla-news-aggregator/shared/ai"
	"bangla-news-aggregator/shared/config"
	"bangla-news-aggregator/shared/imagestore"
	"bangla-news-aggregator/shared/rss"
)

func envTrue(key string) bool  { return strings.EqualFold(strings.TrimSpace(os.Getenv(key)), "true") }
func envFalse(key string) bool { return strings.EqualFold(strings.TrimSpace(os.Getenv(key)), "false") }

// startEnglish puts the English portal (/en) together: its stories table,
// its pages, and (EN_WORKER=true, or in production) the reader of the English
// outlets' feeds, returned unstarted (nil when the feeds are not read here).
func startEnglish(r *gin.Engine, db *gorm.DB, cfg *config.Config, backup imagestore.Backup) (*enusecase.Ingest, error) {
	if err := enrepo.Migrate(db); err != nil {
		return nil, err
	}
	articles := enrepo.NewArticleRepository(db)
	if err := enhandler.Mount(r, enusecase.NewPortal(articles)); err != nil {
		return nil, err
	}
	if !envTrue("EN_WORKER") && (cfg.AppEnv != "production" || envFalse("EN_WORKER")) {
		return nil, nil
	}
	var images *imagestore.Store
	// English photos are shown from their outlets by default: keeping a copy
	// of each (and its database backup) would fill a free database fast.
	if cfg.ImageStorageDir != "" && envTrue("EN_CACHE_IMAGES") {
		images = imagestore.New(cfg.ImageStorageDir, "/img")
		images.Backup = backup
	}
	rewrites, _ := strconv.Atoi(os.Getenv("EN_DAILY_REWRITES"))
	if rewrites == 0 {
		// About a day's English news; the AI desk's free quotas (Gemini, then
		// Groq, Cohere, Cloudflare) take it.
		rewrites = 150
	}
	log.Printf("[en] English feeds are read every 20 minutes (%d rewrites a day)", rewrites)
	return enusecase.NewIngest(articles, rss.NewClient(), images, ai.NewGateway(cfg), rewrites), nil
}

// mountEpaperLink sends /epaper, and every address under it, to the
// e-paper: it runs on its own now (epaper/, its own server and container),
// at EPAPER_URL (the local copy's http://localhost:8083 by default). The
// portals' "E-paper" links keep working.
func mountEpaperLink(r *gin.Engine) {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("EPAPER_URL")), "/")
	if base == "" {
		base = "http://localhost:8083"
	}
	to := func(c *gin.Context) { c.Redirect(http.StatusFound, base+c.Request.URL.RequestURI()) }
	r.GET("/epaper", to)
	r.GET("/epaper/*path", to)
	log.Printf("[main] the e-paper runs on its own: /epaper goes to %s", base)
}
