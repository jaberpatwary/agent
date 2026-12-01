package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"bangla-news-aggregator/epaper/backend/domain"
)

// Hosted is the hosted site whose e-paper a local copy shows (EN_MIRROR):
// it hands out each edition with its stories and the Star's page plans it
// is set on (/epaper/export).
type Hosted struct {
	base   string
	client *http.Client
}

// NewHosted is the hosted site at base.
func NewHosted(base string) *Hosted {
	return &Hosted{base: strings.TrimRight(base, "/"), client: &http.Client{Timeout: 90 * time.Second}}
}

// Base is the hosted site's address.
func (h *Hosted) Base() string { return h.base }

// Export is an edition as the hosted site hands it out: the latest, or a
// day's.
func (h *Hosted) Export(ctx context.Context, date string) (domain.EdExport, error) {
	var ex domain.EdExport
	u := h.base + "/epaper/export"
	if date != "" {
		u += "?date=" + url.QueryEscape(date)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return ex, err
	}
	res, err := h.client.Do(req)
	if err != nil {
		return ex, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return ex, fmt.Errorf("%s: %s", u, res.Status)
	}
	return ex, json.NewDecoder(res.Body).Decode(&ex)
}
