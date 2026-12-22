package english

import (
	"image"
	"image/color"
	"strings"
	"testing"
)

// Only the site's own photos are made smaller here; the e-paper's addresses
// for them; a page's hidden text has no photo to fetch.
func TestEPImg(t *testing.T) {
	for u, ok := range map[string]bool{
		"https://www.thedailystar.net/sites/default/files/2026-11/a.jpg":    true,
		"https://images.thedailystar.net/sites/default/files/2026-11/b.jpg": true,
		"https://evil.example/a.jpg":                                        false,
		"file:///etc/passwd":                                                false,
		"https://www.thedailystar.net.evil/":                                false,
	} {
		if epImgHost(u) != ok {
			t.Errorf("epImgHost(%q) = %v", u, !ok)
		}
	}
	if got := epImg("https://www.thedailystar.net/sites/default/files/2026-11/a b.jpg", 1000); got != "/epaper/img?w=1000&u=https%3A%2F%2Fwww.thedailystar.net%2Fsites%2Fdefault%2Ffiles%2F2026-11%2Fa+b.jpg" {
		t.Errorf("epImg %q", got)
	}
	if got := epImg("https://other.example/x.jpg", 1000); got != "https://other.example/x.jpg" {
		t.Errorf("another site's photo is kept: %q", got)
	}
	body := `<p>One.</p><figure><img src="https://www.thedailystar.net/x.jpg" alt=""><figcaption>Photo: Star</figcaption></figure><p>Two <img src="https://www.thedailystar.net/y.jpg">.</p>`
	if got := textOnly(body); got != `<p>One.</p><p>Two .</p>` {
		t.Errorf("textOnly %q", got)
	}
	small := smallPhotos(body)
	if !strings.Contains(small, `<img src="/epaper/img?w=1000&amp;u=https%3A%2F%2Fwww.thedailystar.net%2Fx.jpg" loading="lazy" alt="">`) || !strings.Contains(small, "<figcaption>Photo: Star</figcaption>") {
		t.Errorf("smallPhotos %q", small)
	}
}

// A photo made smaller keeps its shape and its colours.
func TestShrink(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 400, 300))
	for y := 0; y < 300; y++ {
		for x := 0; x < 400; x++ {
			c := color.RGBA{200, 40, 40, 255}
			if x >= 200 {
				c = color.RGBA{40, 40, 200, 255}
			}
			src.Set(x, y, c)
		}
	}
	got := shrink(src, 100)
	if b := got.Bounds(); b.Dx() != 100 || b.Dy() != 75 {
		t.Fatalf("size %v", b)
	}
	if r, _, bl, _ := got.At(10, 10).RGBA(); r>>8 != 200 || bl>>8 != 40 {
		t.Errorf("left %v", got.At(10, 10))
	}
	if r, _, bl, _ := got.At(90, 60).RGBA(); r>>8 != 40 || bl>>8 != 200 {
		t.Errorf("right %v", got.At(90, 60))
	}
}
