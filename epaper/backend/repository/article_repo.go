package repository

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"epaper/backend/domain"
)

// ArticleRepository is the English portal's stories (en_articles), which
// the copy's own edition is made from (and a copy of the hosted site keeps):
// read straight from the table, the e-paper needing no English portal code.
type ArticleRepository struct{ db *gorm.DB }

// NewArticleRepository is the English stories table of the database.
func NewArticleRepository(db *gorm.DB) *ArticleRepository { return &ArticleRepository{db: db} }

// listed is the stories the lists show: not those stored with an outlet's
// logo for a photo.
func (r *ArticleRepository) listed() *gorm.DB {
	return r.db.Where("image_url NOT ILIKE ? AND title NOT ILIKE ? AND title NOT ILIKE ?", "%logo%", "promotional content%", "sponsored%")
}

// Latest is the newest stories fit to list.
func (r *ArticleRepository) Latest(n int) []domain.Article {
	var out []domain.Article
	r.listed().Order("published_at desc").Limit(n).Find(&out)
	return out
}

// ByIDs is the stories with these ids.
func (r *ArticleRepository) ByIDs(ids []string) []domain.Article {
	var list []domain.Article
	if len(ids) > 0 {
		r.db.Where("id IN ?", ids).Find(&list)
	}
	return list
}

// Briefs is those of these stories that have no text of their own yet.
func (r *ArticleRepository) Briefs(ids []string) []domain.Article {
	var list []domain.Article
	if len(ids) > 0 {
		r.db.Where("id IN ? AND (content = '' OR content IS NULL)", ids).Find(&list)
	}
	return list
}

// PublishedBetween is the latest stories published from..to.
func (r *ArticleRepository) PublishedBetween(from, to time.Time, limit int) []domain.Article {
	var list []domain.Article
	r.db.Where("published_at >= ? AND published_at < ?", from, to).Order("published_at desc").Limit(limit).Find(&list)
	return list
}

// PublishedBefore is the latest stories published before t.
func (r *ArticleRepository) PublishedBefore(t time.Time, limit int) []domain.Article {
	var list []domain.Article
	r.db.Where("published_at < ?", t).Order("published_at desc").Limit(limit).Find(&list)
	return list
}

// Exists tells there is a story with this id.
func (r *ArticleRepository) Exists(id string) bool {
	var n int64
	r.db.Model(&domain.Article{}).Where("id = ?", id).Count(&n)
	return n > 0
}

// Keep stores a story as another copy has it: one of ours from the same
// address gives way.
func (r *ArticleRepository) Keep(a domain.Article) error {
	if err := r.db.Where("source_url = ? AND id <> ?", a.SourceURL, a.ID).Delete(&domain.Article{}).Error; err != nil {
		return err
	}
	return r.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&a).Error
}
