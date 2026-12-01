package gateway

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
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"bangla-news-aggregator/epaper/backend/domain"
)

// epImgWidths are the widths a photo is made in.
var epImgWidths = []int{1000, 300}

type EPImages struct {
	dir    string
	client *http.Client
	mu     sync.Mutex
	busy   map[string]*sync.WaitGroup
	slots  chan struct{} // two photos made at a time: the server keeps answering pages meanwhile
}

func NewEPImages(dir string) *EPImages {
	if dir == "" {
		dir = "data/images"
	}
	return &EPImages{dir: filepath.Join(dir, "epaper"), client: &http.Client{Timeout: 40 * time.Second},
		busy: map[string]*sync.WaitGroup{}, slots: make(chan struct{}, 2)}
}

func (e *EPImages) path(u string, w int) string {
	h := sha1.Sum([]byte(u))
	k := hex.EncodeToString(h[:])
	return filepath.Join(e.dir, k[:2], k+"-"+strconv.Itoa(w)+".jpg")
}

// serve is /epaper/img: the photo made w wide, from the disk, made now if
// it is not there yet; the site's own photo when it cannot be (a format
// not read here).
func (e *EPImages) Serve(c *gin.Context) {
	u, w := c.Query("u"), domain.Atoi(c.Query("w"))
	ok := false
	for _, x := range epImgWidths {
		ok = ok || x == w
	}
	if !ok || !domain.EPImgHost(u) {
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
func (e *EPImages) make(u string) error {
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
func (e *EPImages) Warm(urls []string) {
	go func() {
		made := 0
		for _, u := range urls {
			if !domain.EPImgHost(u) {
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
