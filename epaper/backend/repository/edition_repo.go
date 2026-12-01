// Package repository keeps the e-paper's data in Postgres: its editions,
// the stories' read counts, the Star's page plans, and the English
// portal's stories it prints. It is the only place the e-paper's code talks
// to the database; the queries are the hosted site's (Render, main).
package repository

import (
	"encoding/json"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"bangla-news-aggregator/epaper/backend/domain"
)

// Migrate makes the e-paper's tables (en_editions, en_epaper_reads,
// en_print_plans) in the shared database, or brings them up to date.
func Migrate(db *gorm.DB) error {
	if err := db.AutoMigrate(&domain.Edition{}, &domain.EpaperRead{}, &domain.PrintPlan{}); err != nil {
		return fmt.Errorf("epaper: migrate: %w", err)
	}
	return nil
}

// EditionRepository is the e-paper's editions (en_editions).
type EditionRepository interface {
	// Get is a day's edition.
	Get(date string) (domain.Edition, bool)
	// For is the edition of a day, or the latest one when that day has
	// none ("": the latest).
	For(date string) (domain.Edition, []domain.EditionPage, error)
	// Dates is the days there are editions of, the latest first.
	Dates(limit int) []string
	Create(ed domain.Edition) error
	SetPages(date, pages string, layout int) error
	SetPagesOnly(date, pages string) error
	// DropMissing takes away the editions from a day on that are not in keep.
	DropMissing(from string, keep []string) error
	// Take keeps an edition as the hosted site hands it out, with its
	// stories and the page plans it is set on, all at once; it returns the
	// pages kept.
	Take(ex domain.EdExport) (string, error)
}

type editionRepository struct{ db *gorm.DB }

// NewEditionRepository is the e-paper's editions.
func NewEditionRepository(db *gorm.DB) EditionRepository { return &editionRepository{db: db} }

func (r *editionRepository) Get(date string) (domain.Edition, bool) {
	var existing domain.Edition
	found := r.db.Where("date = ?", date).First(&existing).Error == nil
	return existing, found
}

func (r *editionRepository) For(date string) (domain.Edition, []domain.EditionPage, error) {
	var ed domain.Edition
	q := r.db.Order("date desc")
	if date != "" {
		q = q.Where("date <= ?", date)
	}
	if err := q.First(&ed).Error; err != nil {
		return ed, nil, err
	}
	var pages []domain.EditionPage
	if err := json.Unmarshal([]byte(ed.Pages), &pages); err != nil {
		return ed, nil, fmt.Errorf("edition %s: %w", ed.Date, err)
	}
	return ed, pages, nil
}

func (r *editionRepository) Dates(limit int) []string {
	var dates []string
	r.db.Model(&domain.Edition{}).Order("date desc").Limit(limit).Pluck("date", &dates)
	return dates
}

func (r *editionRepository) Create(ed domain.Edition) error {
	return r.db.Create(&domain.Edition{Date: ed.Date, Pages: ed.Pages, Layout: ed.Layout}).Error
}

func (r *editionRepository) SetPages(date, pages string, layout int) error {
	return r.db.Model(&domain.Edition{}).Where("date = ?", date).
		Updates(map[string]any{"pages": pages, "layout": layout}).Error
}

func (r *editionRepository) SetPagesOnly(date, pages string) error {
	return r.db.Model(&domain.Edition{}).Where("date = ?", date).Update("pages", pages).Error
}

func (r *editionRepository) DropMissing(from string, keep []string) error {
	return r.db.Where("date >= ? AND date NOT IN ?", from, keep).Delete(&domain.Edition{}).Error
}

func (r *editionRepository) Take(ex domain.EdExport) (string, error) {
	var kept string
	err := r.db.Transaction(func(tx *gorm.DB) error {
		for _, a := range ex.Articles {
			if err := keep(tx, a); err != nil {
				return err
			}
		}
		for _, p := range ex.Plans {
			if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "date"}}, DoUpdates: clause.AssignmentColumns([]string{"plan"})}).Create(&p).Error; err != nil {
				return err
			}
		}
		ed := domain.Edition{Date: ex.Date, Pages: string(ex.Pages), Layout: ex.Layout, CreatedAt: time.Now()}
		if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "date"}}, DoUpdates: clause.AssignmentColumns([]string{"pages", "layout"})}).Create(&ed).Error; err != nil {
			return err
		}
		kept = ed.Pages
		return nil
	})
	return kept, err
}

// keep stores a story as the hosted site has it: one this copy read from
// the same address under another id gives way.
func keep(tx *gorm.DB, a domain.Article) error {
	if err := tx.Where("source_url = ? AND id <> ?", a.SourceURL, a.ID).Delete(&domain.Article{}).Error; err != nil {
		return err
	}
	return tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&a).Error
}

// ReadRepository counts how often each story of a day's e-paper was opened
// (en_epaper_reads).
type ReadRepository interface {
	Count(date, articleID string) error
	ForDate(date string) []domain.EpaperRead
}

type readRepository struct{ db *gorm.DB }

// NewReadRepository is the e-paper's read counts.
func NewReadRepository(db *gorm.DB) ReadRepository { return &readRepository{db: db} }

func (r *readRepository) Count(date, articleID string) error {
	return r.db.Exec(`INSERT INTO en_epaper_reads (date, article_id, count) VALUES (?, ?, 1)
		ON CONFLICT (date, article_id) DO UPDATE SET count = en_epaper_reads.count + 1`, date, articleID).Error
}

func (r *readRepository) ForDate(date string) []domain.EpaperRead {
	var reads []domain.EpaperRead
	r.db.Where("date = ?", date).Find(&reads)
	return reads
}

// PlanRepository is the Star's page plans kept (en_print_plans).
type PlanRepository interface {
	All() []domain.PrintPlan
	Save(p domain.PrintPlan) error
	ForDates(days []string) []domain.PrintPlan
}

type planRepository struct{ db *gorm.DB }

// NewPlanRepository is the page plans kept.
func NewPlanRepository(db *gorm.DB) PlanRepository { return &planRepository{db: db} }

func (r *planRepository) All() []domain.PrintPlan {
	var rows []domain.PrintPlan
	r.db.Find(&rows)
	return rows
}

func (r *planRepository) Save(p domain.PrintPlan) error { return r.db.Save(&p).Error }

func (r *planRepository) ForDates(days []string) []domain.PrintPlan {
	var out []domain.PrintPlan
	r.db.Where("date IN ?", days).Find(&out)
	return out
}

// ArticleRepository is the English portal's stories (en_articles), as the
// e-paper reads them.
type ArticleRepository interface {
	// PublishedBetween is the latest stories published from..to.
	PublishedBetween(from, to time.Time, limit int) []domain.Article
	// PublishedBefore is the latest stories published before t.
	PublishedBefore(t time.Time, limit int) []domain.Article
	ByIDs(ids []string) []domain.Article
	// Briefs is those of these stories that have no text of their own yet.
	Briefs(ids []string) []domain.Article
	Exists(id string) bool
	// Latest is the newest stories fit to list.
	Latest(n int) []domain.Article
	// Keep stores a story as the hosted site has it.
	Keep(a domain.Article) error
}

type articleRepository struct{ db *gorm.DB }

// NewArticleRepository is the English stories the e-paper prints.
func NewArticleRepository(db *gorm.DB) ArticleRepository { return &articleRepository{db: db} }

func (r *articleRepository) PublishedBetween(from, to time.Time, limit int) []domain.Article {
	var stories []domain.Article
	r.db.Where("published_at >= ? AND published_at < ?", from, to).
		Order("published_at desc").Limit(limit).Find(&stories)
	return stories
}

func (r *articleRepository) PublishedBefore(t time.Time, limit int) []domain.Article {
	var stories []domain.Article
	r.db.Where("published_at < ?", t).Order("published_at desc").Limit(limit).Find(&stories)
	return stories
}

func (r *articleRepository) ByIDs(ids []string) []domain.Article {
	var list []domain.Article
	r.db.Where("id IN ?", ids).Find(&list)
	return list
}

func (r *articleRepository) Briefs(ids []string) []domain.Article {
	var briefs []domain.Article
	r.db.Where("id IN ? AND (content = '' OR content IS NULL)", ids).Find(&briefs)
	return briefs
}

func (r *articleRepository) Exists(id string) bool {
	var n int64
	r.db.Model(&domain.Article{}).Where("id = ?", id).Count(&n)
	return n > 0
}

// listed is the stories the lists show: not those stored with an outlet's
// logo for a photo before such stories were left out.
func (r *articleRepository) listed() *gorm.DB {
	return r.db.Where("image_url NOT ILIKE ? AND title NOT ILIKE ? AND title NOT ILIKE ?", "%logo%", "promotional content%", "sponsored%")
}

func (r *articleRepository) Latest(n int) []domain.Article {
	var out []domain.Article
	r.listed().Order("published_at desc").Limit(n).Find(&out)
	return out
}

func (r *articleRepository) Keep(a domain.Article) error { return keep(r.db, a) }
