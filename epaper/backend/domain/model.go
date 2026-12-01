package domain

import "time"

// Edition is one day's e-paper: the stories on each page, in order.
type Edition struct {
	Date      string `gorm:"primaryKey;size:10"` // 2006-01-02, Dhaka time
	Pages     string `gorm:"type:text"`          // JSON []EditionPage
	Layout    int    // the layout rules it was made with (editionLayout)
	CreatedAt time.Time
}

func (Edition) TableName() string { return "en_editions" }

// EpaperRead counts how often a story of a day's e-paper was opened, for the
// e-paper's "Most Popular Article" list.
type EpaperRead struct {
	Date      string `gorm:"primaryKey;size:10"`
	ArticleID string `gorm:"primaryKey;size:36"`
	Count     int
}

func (EpaperRead) TableName() string { return "en_epaper_reads" }

// EditionPage is one printed page of an edition.
type EditionPage struct {
	No      int      `json:"no"`
	Name    string   `json:"name"`
	Group   string   `json:"group,omitempty"`  // a supplement (Business, Lifestyle); "" is the Dhaka Edition
	Layout  string   `json:"layout,omitempty"` // the Star's page it is set like (layoutKey)
	Stories []string `json:"stories"`          // article ids, the lead first
}
