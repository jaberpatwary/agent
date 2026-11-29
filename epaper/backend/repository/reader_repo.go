package repository

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"bangla-news-aggregator/epaper/backend/domain"
)

// ReaderRepository is the e-paper's readers: their accounts, the browsers
// they are signed in on, their subscriptions, the links to set a forgotten
// password, their favourite stories.
type ReaderRepository interface {
	ByEmail(email string) (domain.Reader, bool)
	ByID(id uuid.UUID) (domain.Reader, bool)
	// ByProvider is the reader of a Google or Facebook account.
	ByProvider(provider, id string) (domain.Reader, bool)
	EmailTaken(email string) bool
	Create(r *domain.Reader) error
	SetPassword(id uuid.UUID, hash string) error
	SetProvider(id uuid.UUID, provider, value string) error
	SetProfile(id uuid.UUID, name, phone string) error

	CreateSession(s domain.ReaderSession) error
	// Session is a browser's sign-in by its token's hash; live: not expired.
	Session(hash string, live bool) (domain.ReaderSession, bool)
	DeleteSession(hash string)
	DeleteSessionsOf(readerID uuid.UUID)

	Active(readerID uuid.UUID, now time.Time) (domain.Subscription, bool)
	// LastEnd is when the reader's last subscription running after t ends.
	LastEnd(readerID uuid.UUID, after time.Time) (time.Time, bool)
	Subscriptions(readerID uuid.UUID, limit int) []domain.Subscription
	AddSubscription(s domain.Subscription) error

	CreateResetToken(t domain.ResetToken) error
	ResetToken(hash string, now time.Time) (domain.ResetToken, bool)
	UseResetToken(hash string)

	FavouriteIDs(readerID uuid.UUID, ids []string) []string
	CountFavourites(readerID uuid.UUID, except string) int64
	SaveFavourite(f domain.Favourite) error
	DeleteFavourite(readerID uuid.UUID, storyID string)
	Favourites(readerID uuid.UUID, limit int) []domain.Favourite
}

type readerRepository struct{ db *gorm.DB }

// NewReaderRepository is the readers kept.
func NewReaderRepository(db *gorm.DB) ReaderRepository { return &readerRepository{db: db} }

func (r *readerRepository) ByEmail(email string) (domain.Reader, bool) {
	var x domain.Reader
	return x, email != "" && r.db.Where("email = ?", email).First(&x).Error == nil
}

func (r *readerRepository) ByID(id uuid.UUID) (domain.Reader, bool) {
	var x domain.Reader
	return x, r.db.Where("id = ?", id).First(&x).Error == nil
}

// providerColumn is the readers' column of a sign-in's accounts.
func providerColumn(provider string) (string, bool) {
	switch provider {
	case "google", "facebook":
		return provider, true
	}
	return "", false
}

func (r *readerRepository) ByProvider(provider, id string) (domain.Reader, bool) {
	var x domain.Reader
	col, ok := providerColumn(provider)
	return x, ok && id != "" && r.db.Where(col+" = ?", id).First(&x).Error == nil
}

func (r *readerRepository) EmailTaken(email string) bool {
	var n int64
	r.db.Model(&domain.Reader{}).Where("email = ?", email).Count(&n)
	return n > 0
}

func (r *readerRepository) Create(x *domain.Reader) error { return r.db.Create(x).Error }

func (r *readerRepository) SetPassword(id uuid.UUID, hash string) error {
	return r.db.Model(&domain.Reader{}).Where("id = ?", id).Update("password", hash).Error
}

func (r *readerRepository) SetProvider(id uuid.UUID, provider, value string) error {
	col, ok := providerColumn(provider)
	if !ok {
		return nil
	}
	return r.db.Model(&domain.Reader{}).Where("id = ?", id).Update(col, value).Error
}

func (r *readerRepository) SetProfile(id uuid.UUID, name, phone string) error {
	return r.db.Model(&domain.Reader{}).Where("id = ?", id).Updates(map[string]any{"name": name, "phone": phone}).Error
}

func (r *readerRepository) CreateSession(s domain.ReaderSession) error {
	r.db.Where("expires < ?", time.Now()).Delete(&domain.ReaderSession{})
	return r.db.Create(&s).Error
}

func (r *readerRepository) Session(hash string, live bool) (domain.ReaderSession, bool) {
	var s domain.ReaderSession
	q := r.db.Where("hash = ?", hash)
	if live {
		q = q.Where("expires > ?", time.Now())
	}
	return s, q.First(&s).Error == nil
}

func (r *readerRepository) DeleteSession(hash string) {
	r.db.Where("hash = ?", hash).Delete(&domain.ReaderSession{})
}

func (r *readerRepository) DeleteSessionsOf(readerID uuid.UUID) {
	r.db.Where("reader_id = ?", readerID).Delete(&domain.ReaderSession{})
}

func (r *readerRepository) Active(readerID uuid.UUID, now time.Time) (domain.Subscription, bool) {
	var s domain.Subscription
	return s, r.db.Where("reader_id = ? AND starts <= ? AND ends > ?", readerID, now, now).Order("ends desc").First(&s).Error == nil
}

func (r *readerRepository) LastEnd(readerID uuid.UUID, after time.Time) (time.Time, bool) {
	var s domain.Subscription
	if r.db.Where("reader_id = ? AND ends > ?", readerID, after).Order("ends desc").First(&s).Error != nil {
		return time.Time{}, false
	}
	return s.Ends, true
}

func (r *readerRepository) Subscriptions(readerID uuid.UUID, limit int) []domain.Subscription {
	var subs []domain.Subscription
	r.db.Where("reader_id = ?", readerID).Order("starts desc").Limit(limit).Find(&subs)
	return subs
}

func (r *readerRepository) AddSubscription(s domain.Subscription) error { return r.db.Create(&s).Error }

func (r *readerRepository) CreateResetToken(t domain.ResetToken) error {
	r.db.Where("expires < ?", time.Now()).Delete(&domain.ResetToken{})
	return r.db.Create(&t).Error
}

func (r *readerRepository) ResetToken(hash string, now time.Time) (domain.ResetToken, bool) {
	var t domain.ResetToken
	return t, r.db.Where("hash = ? AND used = ? AND expires > ?", hash, false, now).First(&t).Error == nil
}

func (r *readerRepository) UseResetToken(hash string) {
	r.db.Model(&domain.ResetToken{}).Where("hash = ?", hash).Update("used", true)
}

func (r *readerRepository) FavouriteIDs(readerID uuid.UUID, ids []string) []string {
	out := []string{}
	if len(ids) > 0 {
		r.db.Model(&domain.Favourite{}).Where("reader_id = ? AND story_id IN ?", readerID, ids).Pluck("story_id", &out)
	}
	return out
}

func (r *readerRepository) CountFavourites(readerID uuid.UUID, except string) int64 {
	var n int64
	q := r.db.Model(&domain.Favourite{}).Where("reader_id = ?", readerID)
	if except != "" {
		q = q.Where("story_id <> ?", except)
	}
	q.Count(&n)
	return n
}

func (r *readerRepository) SaveFavourite(f domain.Favourite) error {
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "reader_id"}, {Name: "story_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"date", "page", "page_name", "title", "image"}),
	}).Create(&f).Error
}

func (r *readerRepository) DeleteFavourite(readerID uuid.UUID, storyID string) {
	r.db.Where("reader_id = ? AND story_id = ?", readerID, storyID).Delete(&domain.Favourite{})
}

func (r *readerRepository) Favourites(readerID uuid.UUID, limit int) []domain.Favourite {
	var favs []domain.Favourite
	r.db.Where("reader_id = ?", readerID).Order("created_at desc").Limit(limit).Find(&favs)
	return favs
}
