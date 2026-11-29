// Package repository keeps the English portal's stories in Postgres: the
// only place its code talks to the database.
package repository

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"bangla-news-aggregator/english/backend/domain"
)

// Migrate makes the English portal's tables (en_articles, en_seen) in the
// shared database, or brings them up to date.
func Migrate(db *gorm.DB) error {
	return db.AutoMigrate(&domain.Article{}, &domain.Seen{})
}

// ArticleRepository is what the English portal (and the e-paper, which
// prints its stories) asks of the stories table.
type ArticleRepository interface {
	// The portal's pages: only stories fit to list (listed).
	Latest(n int) []domain.Article
	BySection(section, sub string, limit int) []domain.Article
	Page(offset, limit int) ([]domain.Article, int64)
	Search(query string, offset, limit int) ([]domain.Article, int64)
	Related(a domain.Article, n int) []domain.Article
	Others(id uuid.UUID, n int) []domain.Article
	ByID(id uuid.UUID) (domain.Article, error)

	// The feed reader.
	Seen(links []string) map[string]bool
	MarkSeen(url string)
	TitleSince(title string, since time.Time) bool
	Create(a *domain.Article) error
	RewrittenSince(t time.Time) int64
	SetRewrite(id uuid.UUID, title, content, summary string) error
	SportsAndBusiness() []domain.Article
	SetSection(id uuid.UUID, section, sub string) error

	// The e-paper's editions made from these stories.
	ByIDs(ids []string) []domain.Article
	Briefs(ids []string) []domain.Article
	PublishedBetween(from, to time.Time, limit int) []domain.Article
	PublishedBefore(t time.Time, limit int) []domain.Article
	Exists(id string) bool
	// Keep stores a story as another copy of the portal has it (the e-paper
	// copied from the hosted site): one of ours from the same address gives
	// way.
	Keep(a domain.Article) error
}

type articleRepository struct{ db *gorm.DB }

// NewArticleRepository is the stories table of the shared database.
func NewArticleRepository(db *gorm.DB) ArticleRepository { return &articleRepository{db: db} }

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

func (r *articleRepository) BySection(section, sub string, limit int) []domain.Article {
	var out []domain.Article
	q := r.listed().Order("published_at desc").Limit(limit)
	switch {
	case section == "youth":
		// The outlets have no youth desk: campus and education news stands in.
		q = q.Where("section = 'youth' OR (section = 'news' AND sub = 'education')")
	case section == "ds":
		q = q.Where("section IN ('ds', 'slow-reads')")
	case sub != "":
		q = q.Where("section = ? AND sub = ?", section, sub)
	case section != "":
		q = q.Where("section = ?", section)
	}
	q.Find(&out)
	return out
}

func (r *articleRepository) Page(offset, limit int) ([]domain.Article, int64) {
	var list []domain.Article
	var total int64
	r.listed().Model(&domain.Article{}).Count(&total)
	r.listed().Order("published_at desc").Offset(offset).Limit(limit).Find(&list)
	return list, total
}

func (r *articleRepository) Search(query string, offset, limit int) ([]domain.Article, int64) {
	var list []domain.Article
	var total int64
	like := "%" + query + "%"
	where := r.listed().Model(&domain.Article{}).Where("LOWER(title) LIKE ? OR LOWER(summary) LIKE ?", like, like)
	where.Count(&total)
	where.Order("published_at desc").Offset(offset).Limit(limit).Find(&list)
	return list, total
}

func (r *articleRepository) Related(a domain.Article, n int) []domain.Article {
	var out []domain.Article
	r.listed().Where("section = ? AND sub = ? AND id <> ?", a.Section, a.Sub, a.ID).Order("published_at desc").Limit(n).Find(&out)
	return out
}

func (r *articleRepository) Others(id uuid.UUID, n int) []domain.Article {
	var out []domain.Article
	r.listed().Where("id <> ?", id).Order("published_at desc").Limit(n).Find(&out)
	return out
}

func (r *articleRepository) ByID(id uuid.UUID) (domain.Article, error) {
	var a domain.Article
	err := r.db.First(&a, "id = ?", id).Error
	return a, err
}

func (r *articleRepository) Seen(links []string) map[string]bool {
	out := map[string]bool{}
	if len(links) == 0 {
		return out
	}
	var rows []domain.Seen
	r.db.Where("url IN ?", links).Find(&rows)
	for _, s := range rows {
		out[s.URL] = true
	}
	var known []string
	r.db.Model(&domain.Article{}).Where("source_url IN ?", links).Pluck("source_url", &known)
	for _, u := range known {
		out[u] = true
	}
	return out
}

func (r *articleRepository) MarkSeen(url string) { r.db.Create(&domain.Seen{URL: url}) }

func (r *articleRepository) TitleSince(title string, since time.Time) bool {
	var n int64
	r.db.Model(&domain.Article{}).Where("title = ? AND created_at > ?", title, since).Count(&n)
	return n > 0
}

func (r *articleRepository) Create(a *domain.Article) error { return r.db.Create(a).Error }

func (r *articleRepository) RewrittenSince(t time.Time) int64 {
	var n int64
	r.db.Model(&domain.Article{}).Where("rewritten_at > ? OR (rewritten_at IS NULL AND rewritten AND created_at > ?)", t, t).Count(&n)
	return n
}

func (r *articleRepository) SetRewrite(id uuid.UUID, title, content, summary string) error {
	upd := map[string]any{"title": title, "content": content, "rewritten": true, "rewritten_at": time.Now()}
	if summary != "" {
		upd["summary"] = summary
	}
	return r.db.Model(&domain.Article{}).Where("id = ?", id).Updates(upd).Error
}

func (r *articleRepository) SportsAndBusiness() []domain.Article {
	var list []domain.Article
	r.db.Select("id", "title", "source_url", "section", "sub").
		Where("section IN ?", []string{"sports", "business"}).Find(&list)
	return list
}

func (r *articleRepository) SetSection(id uuid.UUID, section, sub string) error {
	return r.db.Model(&domain.Article{}).Where("id = ?", id).
		Updates(map[string]any{"section": section, "sub": sub}).Error
}

func (r *articleRepository) ByIDs(ids []string) []domain.Article {
	var list []domain.Article
	if len(ids) > 0 {
		r.db.Where("id IN ?", ids).Find(&list)
	}
	return list
}

func (r *articleRepository) Briefs(ids []string) []domain.Article {
	var list []domain.Article
	if len(ids) > 0 {
		r.db.Where("id IN ? AND (content = '' OR content IS NULL)", ids).Find(&list)
	}
	return list
}

func (r *articleRepository) PublishedBetween(from, to time.Time, limit int) []domain.Article {
	var list []domain.Article
	r.db.Where("published_at >= ? AND published_at < ?", from, to).Order("published_at desc").Limit(limit).Find(&list)
	return list
}

func (r *articleRepository) PublishedBefore(t time.Time, limit int) []domain.Article {
	var list []domain.Article
	r.db.Where("published_at < ?", t).Order("published_at desc").Limit(limit).Find(&list)
	return list
}

func (r *articleRepository) Exists(id string) bool {
	var n int64
	r.db.Model(&domain.Article{}).Where("id = ?", id).Count(&n)
	return n > 0
}

func (r *articleRepository) Keep(a domain.Article) error {
	tx := r.db
	if err := tx.Where("source_url = ? AND id <> ?", a.SourceURL, a.ID).Delete(&domain.Article{}).Error; err != nil {
		return err
	}
	return tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&a).Error
}
