package canvas

import (
	"math"
	"testing"

	"dot/internal/document"
)

func testPageStack(n int) *Canvas {
	doc := document.New()
	p := *doc.Pages[0]
	doc.Pages = make([]*document.Page, n)
	for i := range doc.Pages {
		page := p
		page.Width = float32(250 + 50*(i%8))
		page.Height = float32(500 + 61*(i%11))
		doc.Pages[i] = &page
	}
	c := &Canvas{Doc: doc}
	c.layoutPages()
	return c
}

func TestTabletPageBandMatchesMixedPaperFullScan(t *testing.T) {
	c := testPageStack(600)
	for y := float32(-700); y < c.contentH+900; y += 517.25 {
		for _, h := range []float32{0, 98, 870, 3000} {
			first, end := c.pageBand(y, y+h)
			found, wantNearest, best := 0, 0, math.Inf(1)
			for i, p := range c.Doc.Pages {
				want := c.tops[i] <= y+h && c.tops[i]+p.Height >= y
				if want {
					found++
				}
				if (first <= i && i < end) != want {
					t.Fatalf("band %v–%v [%d:%d] disagrees on mixed page %d", y, y+h, first, end, i)
				}
				d := math.Abs(float64(c.tops[i] + p.Height/2 - (y + h/2)))
				if d < best {
					wantNearest, best = i, d
				}
			}
			if first+found != end || c.nearestPage(y+h/2) != wantNearest {
				t.Fatalf("bad viewport/page indicator (%d, %d)", first, end)
			}
		}
	}
	if c.nearestPage((c.Doc.Pages[0].Height/2+c.tops[1]+c.Doc.Pages[1].Height/2)/2) != 0 {
		t.Fatal("midpoint tie should keep the earlier page")
	}
}

var bandBenchSink int

func BenchmarkTabletViewportGeometry(b *testing.B) {
	c := testPageStack(600)
	b.Run("full_scan", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			top := c.tops[i%len(c.tops)] + 30
			bottom := top + 930
			n, nearest, dist := 0, 0, math.Inf(1)
			for j, p := range c.Doc.Pages {
				if c.tops[j] <= bottom && c.tops[j]+p.Height >= top {
					n++
				}
				d := math.Abs(float64(c.tops[j] + p.Height/2 - top - 465))
				if d < dist {
					nearest, dist = j, d
				}
			}
			bandBenchSink = n + nearest
		}
	})
	b.Run("indexed", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			top := c.tops[i%len(c.tops)] + 30
			start, end := c.pageBand(top, top+930)
			bandBenchSink = end - start + c.nearestPage(top+465)
		}
	})
}
