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
	epdomain "bangla-news-aggregator/epaper/backend/domain"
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
// outlets' feeds, returned unstarted so the e-paper can join its rounds.
func startEnglish(r *gin.Engine, db *gorm.DB, cfg *config.Config, backup imagestore.Backup) (enrepo.ArticleRepository, *enusecase.Ingest, error) {
	if err := enrepo.Migrate(db); err != nil {
		return nil, nil, err
	}
	articles := enrepo.NewArticleRepository(db)
	if err := enhandler.Mount(r, enusecase.NewPortal(articles)); err != nil {
		return nil, nil, err
	}
	if !envTrue("EN_WORKER") && (cfg.AppEnv != "production" || envFalse("EN_WORKER")) {
		return articles, nil, nil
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
		// About a day's English news plus the e-paper's stories; the AI
		// desk's free quotas (Gemini, then Groq, Cohere, Cloudflare) take it.
		rewrites = 150
	}
	log.Printf("[en] English feeds are read every 20 minutes (%d rewrites a day)", rewrites)
	return articles, enusecase.NewIngest(articles, rss.NewClient(), images, ai.NewGateway(cfg), rewrites), nil
}

// startEpaper puts the e-paper (/epaper) together: the Daily Star edition
// made from the Star's website (DS_EPAPER=true, this copy only), or a copy
// of the hosted site's (EN_MIRROR), or its own made from the English
// portal's stories; its readers' panel; its photos made smaller.
func startEpaper(r *gin.Engine, db *gorm.DB, cfg *config.Config, articles enrepo.ArticleRepository, ingest *enusecase.Ingest) error {
	ds := envTrue("DS_EPAPER")
	if err := eprepo.Migrate(db, ds); err != nil {
		return err
	}
	planRepo := eprepo.NewPlanRepository(db)
	plans := epusecase.NewPlans(planRepo, epgateway.NewEPBeta())
	plans.Load()
	own := eprepo.NewEditionRepository(db, "en_editions")
	shown := own
	var stories eprepo.DSStoryRepository
	var notes eprepo.EditorNoteRepository
	if ds {
		stories, notes = eprepo.NewDSStoryRepository(db), eprepo.NewEditorNoteRepository(db)
		shown = eprepo.NewEditionRepository(db, epdomain.DSEditionsTable)
	}
	// A local copy can show the hosted site's e-paper; the Daily Star edition
	// replaces both that and the copy's own.
	mirrorFrom := strings.TrimSpace(os.Getenv("EN_MIRROR"))
	if ds {
		mirrorFrom = ""
	}
	var mirror *epusecase.Mirror
	if mirrorFrom != "" {
		mirror = epusecase.NewMirror(mirrorFrom, own, articles, plans)
		mirror.Start()
	}
	images := epgateway.NewEPImages(cfg.ImageStorageDir)
	accounts := epusecase.NewAccounts(eprepo.NewReaderRepository(db), epusecase.AccountsConfig{
		Paywall:  envTrue("EPAPER_PAYWALL"),
		Payment:  strings.ToLower(strings.TrimSpace(os.Getenv("EPAPER_PAYMENT"))),
		Google:   epgateway.Google(os.Getenv("GOOGLE_CLIENT_ID"), os.Getenv("GOOGLE_CLIENT_SECRET")),
		Facebook: epgateway.Facebook(os.Getenv("FACEBOOK_APP_ID"), os.Getenv("FACEBOOK_APP_SECRET")),
		Mail: epgateway.Mailer{Host: os.Getenv("SMTP_HOST"), Port: os.Getenv("SMTP_PORT"), User: os.Getenv("SMTP_USER"),
			Pass: os.Getenv("SMTP_PASS"), From: os.Getenv("SMTP_FROM")},
	})
	viewer := epusecase.NewViewer(epusecase.ViewerSources{DS: ds, Editions: shown, Own: own, Stories: stories, Notes: notes,
		Articles: articles, Reads: eprepo.NewReadRepository(db), Plans: planRepo, Mirror: mirror})
	if err := ephandler.Mount(r, viewer, accounts, images); err != nil {
		return err
	}
	if ds {
		// The AI night editor, unless DS_AI_EDITOR=false.
		var editor *epusecase.DSEditor
		if !envFalse("DS_AI_EDITOR") {
			editor = epusecase.NewDSEditor(stories, notes, ai.NewGateway(cfg))
		}
		fetcher := epusecase.NewDSFetcher(stories, epgateway.NewDSWeb())
		fetcher.Start()
		epusecase.NewDSEditions(shown, stories, fetcher, editor, plans, images).Start()
	}
	// The copy's own edition is made around the English feed reader's
	// rounds; a copy of the hosted site, or the Daily Star edition, makes
	// none.
	if ingest != nil && mirrorFrom == "" && !ds {
		editions := epusecase.NewEnglishEditions(own, articles, ingest, plans)
		ingest.Before, ingest.After = editions.Before, editions.After
	}
	return nil
}
