package domain

import (
	"time"
)

// DSEditorNote is the AI editor's work on one edition.
type DSEditorNote struct {
	Date      string `gorm:"primaryKey;size:10"`
	Model     string `gorm:"size:120"`  // who answered: provider/model
	Front     string `gorm:"type:text"` // JSON: story ids, the lead first
	Back      string `gorm:"type:text"`
	Desks     string `gorm:"type:text"` // JSON: story id -> the desk it set
	Issues    string `gorm:"type:text"` // JSON: []dsIssue
	Reviewed  bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (DSEditorNote) TableName() string { return "ds_editor_notes" }

// dsIssue is a problem the AI editor found on a page.
type DSIssue struct {
	Page  int    `json:"page"`
	Story string `json:"story"` // its headline
	Kind  string `json:"kind"`  // duplicate, wrong-page, not-news, other
	Note  string `json:"note"`
}

// dsPicks are the AI editor's front and back pages, story ids in order.
type DSPicks struct {
	Front, Back []string
}
