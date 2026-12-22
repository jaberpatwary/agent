package english

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	imgdraw "image/draw"
	_ "image/gif" // the site's photos: JPEG, PNG and now and then GIF
	"image/jpeg"
	_ "image/png"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// The e-paper's photos, smaller and kept on this computer. The site's own
// are as taken, 1 to 3 MB each; a page shows them 1000 wide at most, the
// page list a few dozen. /epaper/img?u=<the site's photo>&w=1000 is that
// photo made 1000 wide (300 for the page list), as JPEG, once: kept on disk
// and then served at once, and kept by the browser. (The InDesign export
// takes the site's own photo, for print.)

// epImgWidths are the widths a photo is made in.
var epImgWidths = []int{1000, 300}

type epImages struct {
	dir    string
	client *http.Client
	mu     sync.Mutex
	busy   map[string]*sync.WaitGroup
	slots  chan struct{} // two photos made at a time: the server keeps answering pages meanwhile
}

func newEPImages(dir string) *epImages {
	if dir == "" {
		dir = "data/images"
	}
	return &epImages{dir: filepath.Join(dir, "epaper"), client: &http.Client{Timeout: 40 * time.Second},
		busy: map[string]*sync.WaitGroup{}, slots: make(chan struct{}, 2)}
}

// epImgHost tells a photo is the site's own: only those are made smaller
// here (this is no open proxy).
func epImgHost(u string) bool {
	p, err := url.Parse(u)
	if err != nil || (p.Scheme != "https" && p.Scheme != "http") {
		return false
	}
	switch strings.ToLower(p.Hostname()) {
	case "www.thedailystar.net", "thedailystar.net", "images.thedailystar.net", "tds-images.thedailystar.net":
		return true
	}
	return false
}

// epImg is the address of a story's photo as the e-paper shows it: the
// site's own made w wide here; a photo from anywhere else as it is.
func epImg(u string, w int) string {
	if !epImgHost(u) {
		return u
	}
	return "/epaper/img?w=" + strconv.Itoa(w) + "&u=" + url.QueryEscape(u)
}

var (
	epFigureRe = regexp.MustCompile(`(?is)<figure\b.*?</figure>`)
	epImgTagRe = regexp.MustCompile(`(?i)<img\b[^>]*>`)
	epImgSrcRe = regexp.MustCompile(`(?i)(<img\b[^>]*\bsrc=")([^"]+)(")`)
)

// textOnly is a story's text without its photos: what a page's box pours
// into its columns (a photo inside it would only be fetched for nothing).
func textOnly(html string) string {
	return epImgTagRe.ReplaceAllString(epFigureRe.ReplaceAllString(html, ""), "")
}

// smallPhotos is a story's text with its photos made smaller here.
func smallPhotos(html string) string {
	return epImgSrcRe.ReplaceAllStringFunc(html, func(m string) string {
		p := epImgSrcRe.FindStringSubmatch(m)
		return p[1] + strings.ReplaceAll(epImg(htmlUnescape(p[2]), 1000), "&", "&amp;") + p[3] + ` loading="lazy"`
	})
}

func htmlUnescape(s string) string { return strings.ReplaceAll(s, "&amp;", "&") }

func (e *epImages) path(u string, w int) string {
	h := sha1.Sum([]byte(u))
	k := hex.EncodeToString(h[:])
	return filepath.Join(e.dir, k[:2], k+"-"+strconv.Itoa(w)+".jpg")
}

// serve is /epaper/img: the photo made w wide, from the disk, made now if
// it is not there yet; the site's own photo when it cannot be (a format
// not read here).
func (e *epImages) serve(c *gin.Context) {
	u, w := c.Query("u"), atoi(c.Query("w"))
	ok := false
	for _, x := range epImgWidths {
		ok = ok || x == w
	}
	if !ok || !epImgHost(u) {
		c.Status(http.StatusBadRequest)
		return
	}
	p := e.path(u, w)
	if _, err := os.Stat(p); err != nil {
		if err := e.make(u); err != nil {
			log.Printf("[epaper] photo %s: %v", u, err)
			c.Header("Cache-Control", "public, max-age=3600")
			c.Redirect(http.StatusFound, u)
			return
		}
	}
	c.Header("Cache-Control", "public, max-age=31536000, immutable")
	c.File(p)
}

// make fetches a photo once and keeps it in every width (one at a time for
// a photo asked for twice at once).
func (e *epImages) make(u string) error {
	e.mu.Lock()
	if wg, ok := e.busy[u]; ok {
		e.mu.Unlock()
		wg.Wait()
		if _, err := os.Stat(e.path(u, epImgWidths[0])); err != nil {
			return errors.New("not made")
		}
		return nil
	}
	wg := &sync.WaitGroup{}
	wg.Add(1)
	e.busy[u] = wg
	e.mu.Unlock()
	defer func() {
		e.mu.Lock()
		delete(e.busy, u)
		e.mu.Unlock()
		wg.Done()
	}()
	e.slots <- struct{}{}
	defer func() { <-e.slots }()
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/122.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "image/jpeg,image/png,image/gif;q=0.9,*/*;q=0.1")
	res, err := e.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s", res.Status)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 25<<20))
	if err != nil {
		return err
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	for _, w := range epImgWidths {
		img := src
		if src.Bounds().Dx() > w {
			img = shrink(src, w)
		}
		var b bytes.Buffer
		if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 82}); err != nil {
			return err
		}
		p := e.path(u, w)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		tmp := p + ".tmp"
		if err := os.WriteFile(tmp, b.Bytes(), 0o644); err != nil {
			return err
		}
		if err := os.Rename(tmp, p); err != nil {
			return err
		}
	}
	return nil
}

// shrink makes an image w wide, each new pixel the mean of those it
// covers (a photo made smaller keeps its detail, without jagged edges).
func shrink(src image.Image, w int) image.Image {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	h := max(1, sh*w/sw)
	rgba := image.NewRGBA(image.Rect(0, 0, sw, sh))
	imgdraw.Draw(rgba, rgba.Bounds(), src, b.Min, imgdraw.Src)
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		y0, y1 := y*sh/h, max((y+1)*sh/h, y*sh/h+1)
		for x := 0; x < w; x++ {
			x0, x1 := x*sw/w, max((x+1)*sw/w, x*sw/w+1)
			var r, g, bl, a, n uint32
			for yy := y0; yy < y1; yy++ {
				i := yy*rgba.Stride + x0*4
				for xx := x0; xx < x1; xx++ {
					r += uint32(rgba.Pix[i])
					g += uint32(rgba.Pix[i+1])
					bl += uint32(rgba.Pix[i+2])
					a += uint32(rgba.Pix[i+3])
					n++
					i += 4
				}
			}
			j := y*dst.Stride + x*4
			dst.Pix[j], dst.Pix[j+1], dst.Pix[j+2], dst.Pix[j+3] = uint8(r/n), uint8(g/n), uint8(bl/n), uint8(a/n)
		}
	}
	return dst
}

// warm makes, one after another, the photos an edition shows, so its
// readers find them made.
func (e *epImages) warm(urls []string) {
	go func() {
		made := 0
		for _, u := range urls {
			if !epImgHost(u) {
				continue
			}
			if _, err := os.Stat(e.path(u, epImgWidths[0])); err == nil {
				continue
			}
			if err := e.make(u); err == nil {
				made++
			}
			time.Sleep(300 * time.Millisecond)
		}
		if made > 0 {
			log.Printf("[epaper] %d photos made smaller for the edition", made)
		}
	}()
}
