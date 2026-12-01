package main

import (
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	enhandler "bangla-news-aggregator/english/backend/handler"
	enrepo "bangla-news-aggregator/english/backend/repository"
	enusecase "bangla-news-aggregator/english/backend/usecase"
	epgateway "bangla-news-aggregator/epaper/backend/gateway"
	ephandler "bangla-news-aggregator/epaper/backend/handler"
	eprepo "bangla-news-aggregator/epaper/backend/repository"
	epusecase "bangla-news-aggregator/epaper/backend/usecase"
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

// startEpaper puts the e-paper (/epaper) together: each day's edition made
// from the English portal's stories on the Star's page plans, around the
// rounds of the English feed reader (ingest, nil when it does not run here),
// or, with EN_MIRROR, the hosted site's e-paper copied.
func startEpaper(r *gin.Engine, db *gorm.DB, ingest *enusecase.Ingest) error {
	if err := eprepo.Migrate(db); err != nil {
		return err
	}
	editions := eprepo.NewEditionRepository(db)
	articles := eprepo.NewArticleRepository(db)
	planRepo := eprepo.NewPlanRepository(db)
	plans := epusecase.NewPlans(planRepo, epgateway.NewEPBeta())
	plans.Load()
	// A local copy can show the hosted site's e-paper.
	var mirror *epusecase.Mirror
	if mirrorFrom := strings.TrimSpace(os.Getenv("EN_MIRROR")); mirrorFrom != "" {
		mirror = epusecase.NewMirror(mirrorFrom, editions, articles)
		mirror.Start()
	}
	viewer := epusecase.NewViewer(editions, articles, eprepo.NewReadRepository(db), planRepo, mirror)
	if err := ephandler.Mount(r, viewer); err != nil {
		return err
	}
	// A copy that takes the hosted site's e-paper makes none of its own and
	// fetches no page plans: they come with the editions.
	if ingest != nil && mirror == nil {
		editions := epusecase.NewEnglishEditions(editions, articles, ingest, plans)
		ingest.Before, ingest.After = editions.Before, editions.After
	}
	return nil
}
