// Package repository keeps the e-paper's data in Postgres: editions and
// their page plans, The Daily Star's stories, the AI editor's notes, the
// readers. It is the only place the e-paper's code talks to the database.
package repository

import (
	"encoding/json"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"epaper/backend/domain"
)

// Migrate makes the e-paper's tables in its database (or brings them up to
// date); ds: the Daily Star edition's too (DS_EPAPER).
func Migrate(db *gorm.DB, ds bool) error {
	if err := db.AutoMigrate(&domain.Edition{}, &domain.EpaperRead{}, &domain.PrintPlan{}); err != nil {
		return fmt.Errorf("epaper: migrate: %w", err)
	}
	// The English portal's stories (en_articles), which the copy's own
	// edition and a copy of the hosted site's are made of. The portal makes
	// and keeps that table; the e-paper makes it only on a database of its
	// own, and never changes the portal's.
	if !db.Migrator().HasTable(&domain.Article{}) {
		if err := db.AutoMigrate(&domain.Article{}); err != nil {
			return fmt.Errorf("epaper: migrate en_articles: %w", err)
		}
	}
	if ds {
		if err := db.AutoMigrate(&domain.DSStory{}, &domain.DSRank{}, &domain.DSEditorNote{}); err != nil {
			return fmt.Errorf("epaper: migrate ds_stories: %w", err)
		}
		if err := db.Table(domain.DSEditionsTable).AutoMigrate(&domain.Edition{}); err != nil {
			return fmt.Errorf("epaper: migrate %s: %w", domain.DSEditionsTable, err)
		}
	}
	if err := db.AutoMigrate(&domain.Reader{}, &domain.ReaderSession{}, &domain.Subscription{}, &domain.ResetToken{}, &domain.Favourite{}); err != nil {
		return fmt.Errorf("epaper: migrate readers: %w", err)
	}
	return nil
}

// EditionRepository is a table of editions: the copy's own (en_editions,
// made from the English portal's stories) or the Daily Star edition's
// (ds_editions).
type EditionRepository interface {
	// For is the edition of a day, or the latest before it ("": the latest).
	For(date string) (domain.Edition, []domain.EditionPage, error)
	Get(date string) (domain.Edition, bool)
	// OlderLayout is a day's edition when made by layout rules older than
	// layout.
	OlderLayout(date string, layout int) (domain.Edition, bool)
	Dates(limit int) []string
	Create(ed domain.Edition) error
	SetPages(date, pages string, layout int) error
	SetPagesOnly(date, pages string) error
	// Upsert keeps an edition, its pages and layout replacing a day's own.
	Upsert(ed domain.Edition) error
	// DropMissing takes away the editions from a day on that are not in keep.
	DropMissing(from string, keep []string) error
}

type editionRepository struct {
	db    *gorm.DB
	table string
}

// NewEditionRepository is the editions kept in table (en_editions,
// ds_editions).
func NewEditionRepository(db *gorm.DB, table string) EditionRepository {
	return &editionRepository{db: db, table: table}
}

func (r *editionRepository) q() *gorm.DB { return r.db.Table(r.table) }

func (r *editionRepository) For(date string) (domain.Edition, []domain.EditionPage, error) {
	var ed domain.Edition
	q := r.q().Order("date desc")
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

func (r *editionRepository) Get(date string) (domain.Edition, bool) {
	var ed domain.Edition
	return ed, r.q().Where("date = ?", date).First(&ed).Error == nil
}

func (r *editionRepository) OlderLayout(date string, layout int) (domain.Edition, bool) {
	var ed domain.Edition
	return ed, r.q().Where("date = ? AND layout < ?", date, layout).First(&ed).Error == nil
}

func (r *editionRepository) Dates(limit int) []string {
	var dates []string
	r.q().Order("date desc").Limit(limit).Pluck("date", &dates)
	return dates
}

func (r *editionRepository) Create(ed domain.Edition) error { return r.q().Create(&ed).Error }

func (r *editionRepository) SetPages(date, pages string, layout int) error {
	return r.q().Where("date = ?", date).Updates(map[string]any{"pages": pages, "layout": layout}).Error
}

func (r *editionRepository) SetPagesOnly(date, pages string) error {
	return r.q().Where("date = ?", date).Update("pages", pages).Error
}

func (r *editionRepository) Upsert(ed domain.Edition) error {
	return r.q().Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "date"}}, DoUpdates: clause.AssignmentColumns([]string{"pages", "layout"})}).Create(&ed).Error
}

func (r *editionRepository) DropMissing(from string, keep []string) error {
	return r.q().Where("date >= ? AND date NOT IN ?", from, keep).Delete(&domain.Edition{}).Error
}

// ReadRepository counts how often each story of a day's e-paper is opened
// (en_epaper_reads), for "Most Popular Article".
type ReadRepository interface {
	Count(date, id string) error
	ForDate(date string) []domain.EpaperRead
}

type readRepository struct{ db *gorm.DB }

// NewReadRepository is the stories' read counts.
func NewReadRepository(db *gorm.DB) ReadRepository { return &readRepository{db: db} }

func (r *readRepository) Count(date, id string) error {
	return r.db.Exec(`INSERT INTO en_epaper_reads (date, article_id, count) VALUES (?, ?, 1)
		ON CONFLICT (date, article_id) DO UPDATE SET count = en_epaper_reads.count + 1`, date, id).Error
}

func (r *readRepository) ForDate(date string) []domain.EpaperRead {
	var reads []domain.EpaperRead
	r.db.Where("date = ?", date).Find(&reads)
	return reads
}

// PlanRepository is The Daily Star's page plans of each day, as read from
// epbeta (en_print_plans).
type PlanRepository interface {
	All() []domain.PrintPlan
	ForDates(days []string) []domain.PrintPlan
	Save(p domain.PrintPlan) error
}

type planRepository struct{ db *gorm.DB }

// NewPlanRepository is the page plans kept.
func NewPlanRepository(db *gorm.DB) PlanRepository { return &planRepository{db: db} }

func (r *planRepository) All() []domain.PrintPlan {
	var rows []domain.PrintPlan
	r.db.Find(&rows)
	return rows
}

func (r *planRepository) ForDates(days []string) []domain.PrintPlan {
	var rows []domain.PrintPlan
	if len(days) > 0 {
		r.db.Where("date IN ?", days).Find(&rows)
	}
	return rows
}

func (r *planRepository) Save(p domain.PrintPlan) error {
	return r.db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "date"}}, DoUpdates: clause.AssignmentColumns([]string{"plan"})}).Create(&p).Error
}
