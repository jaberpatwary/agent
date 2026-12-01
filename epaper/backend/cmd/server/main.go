// Command server runs the e-paper on its own: its own program, port and
// Docker container, needing only a Postgres database. It shows, by its
// settings (config.go):
//
//   - the Daily Star edition, made from thedailystar.net every night
//     (DS_EPAPER=true), with its AI night editor;
//   - or a copy of the hosted site's e-paper (EN_MIRROR);
//   - or its own edition, made from the English portal's stories (the
//     en_articles table the news portal fills).
//
// with its readers' panel (sign-in, subscriptions, favourites) and its
// photos made smaller.
//
//	cd epaper
//	go run ./backend/cmd/server        # http://localhost:8080/epaper
//
// In Docker it is the "epaper" service of the project's docker-compose.yml
// (http://localhost:8083/epaper); epaper/docker-compose.yml runs it alone,
// with a database of its own.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"epaper/backend/domain"
	"epaper/backend/gateway"
	"epaper/backend/gateway/ai"
	"epaper/backend/handler"
	"epaper/backend/repository"
	"epaper/backend/usecase"
)

func main() {
	cfg := load()

	db, err := openDB(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("[epaper] database connection failed: %v", err)
	}
	if err := repository.Migrate(db, cfg.DS); err != nil {
		log.Fatalf("[epaper] tables: %v", err)
	}
	log.Println("[epaper] connected to Postgres, tables ready")

	r := gin.Default()
	// Only a proxy on this computer or its private network (Docker's, a
	// host's load balancer) may say who the reader is (X-Forwarded-For): the
	// sign-in panel counts tries by it.
	if err := r.SetTrustedProxies([]string{"127.0.0.1", "::1", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"}); err != nil {
		log.Fatalf("[epaper] trusted proxies: %v", err)
	}
	r.Use(securityHeaders)
	r.GET("/health", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) })
	r.GET("/", func(c *gin.Context) { c.Redirect(http.StatusFound, "/epaper") })
	r.StaticFile("/favicon.ico", handler.StaticDir+"/favicon.ico")
	// "Home" and a story's "Read on thedailystar.net" are the news portal's
	// pages (/en), another program now.
	toPortal := func(c *gin.Context) { c.Redirect(http.StatusFound, cfg.PortalURL+c.Request.URL.RequestURI()) }
	r.GET("/en", toPortal)
	r.GET("/en/*path", toPortal)

	if err := start(r, db, cfg); err != nil {
		log.Fatalf("[epaper] not started: %v", err)
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		// A photo made smaller the first time it is asked for can take its
		// fetch's 40 seconds.
		WriteTimeout: 90 * time.Second,
		IdleTimeout:  2 * time.Minute,
	}
	go func() {
		log.Printf("[epaper] listening on :%s (Daily Star edition: %v)", cfg.Port, cfg.DS)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[epaper] server failed: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("[epaper] shutting down...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("[epaper] forced shutdown: %v", err)
	}
	log.Println("[epaper] stopped")
}

// start puts the e-paper together: its tables, the edition it shows and
// what makes it, its readers' panel, its pages.
func start(r *gin.Engine, db *gorm.DB, cfg settings) error {
	articles := repository.NewArticleRepository(db) // the English portal's stories
	planRepo := repository.NewPlanRepository(db)
	plans := usecase.NewPlans(planRepo, gateway.NewEPBeta())
	plans.Load()
	own := repository.NewEditionRepository(db, "en_editions")
	shown := own
	var stories repository.DSStoryRepository
	var notes repository.EditorNoteRepository
	if cfg.DS {
		stories, notes = repository.NewDSStoryRepository(db), repository.NewEditorNoteRepository(db)
		shown = repository.NewEditionRepository(db, domain.DSEditionsTable)
	}
	var mirror *usecase.Mirror
	if cfg.Mirror != "" {
		mirror = usecase.NewMirror(cfg.Mirror, own, articles, plans)
		mirror.Start()
	}
	images := gateway.NewEPImages(cfg.ImageDir)
	accounts := usecase.NewAccounts(repository.NewReaderRepository(db), usecase.AccountsConfig{
		Paywall:  cfg.Paywall,
		Payment:  cfg.Payment,
		Google:   gateway.Google(cfg.GoogleID, cfg.GoogleSecret),
		Facebook: gateway.Facebook(cfg.FacebookID, cfg.FacebookSecret),
		Mail: gateway.Mailer{Host: cfg.SMTPHost, Port: cfg.SMTPPort, User: cfg.SMTPUser,
			Pass: cfg.SMTPPass, From: cfg.SMTPFrom},
	})
	viewer := usecase.NewViewer(usecase.ViewerSources{DS: cfg.DS, Editions: shown, Own: own, Stories: stories, Notes: notes,
		Articles: articles, Reads: repository.NewReadRepository(db), Plans: planRepo, Mirror: mirror})
	if err := handler.Mount(r, viewer, accounts, images); err != nil {
		return err
	}
	switch {
	case cfg.DS:
		// The Star's stories read every 20 minutes, the edition laid out at
		// midnight, the AI night editor (unless DS_AI_EDITOR=false).
		var editor *usecase.DSEditor
		if cfg.AIEditor {
			editor = usecase.NewDSEditor(stories, notes, ai.NewGateway(ai.ConfigFromEnv()))
		}
		fetcher := usecase.NewDSFetcher(stories, gateway.NewDSWeb())
		fetcher.Start()
		usecase.NewDSEditions(shown, stories, fetcher, editor, plans, images).Start()
	case mirror == nil:
		// Its own edition, from the English stories as they are.
		usecase.NewEnglishEditions(own, articles, nil, plans).Start()
	}
	return nil
}

// openDB connects to Postgres and checks it answers.
func openDB(url string) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(url), &gorm.Config{Logger: logger.Default.LogMode(logger.Warn)})
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(10)
	sqlDB.SetMaxIdleConns(5)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return db, sqlDB.PingContext(ctx)
}

// securityHeaders are the headers every page is sent with (the same as the
// news portal's).
func securityHeaders(c *gin.Context) {
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("X-Frame-Options", "DENY")
	c.Header("Referrer-Policy", "strict-origin-when-cross-origin")
	c.Header("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	if c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https" {
		c.Header("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
	}
	c.Next()
}
