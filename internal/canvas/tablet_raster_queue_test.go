//go:build tabletpreview

package canvas

import (
	"testing"
	"time"

	"dot/internal/document"
)

func TestTabletRasterQueueBackpressure(t *testing.T) {
	jobs := make(chan rasterJob, 256)
	for range cap(jobs) {
		jobs <- rasterJob{}
	}
	p := document.New().Pages[0]
	done := make(chan bool, 1)
	go func() { done <- queueRaster(jobs, p, 192) }()
	select {
	case pending := <-done:
		if pending {
			t.Fatal("full queue marked page pending without a slot")
		}
	case <-time.After(time.Second):
		<-jobs
		t.Fatal("blocked waiting for a worker that needs the same lock")
	}
	for len(jobs) != 0 {
		<-jobs
	}
	if !queueRaster(jobs, p, 192) {
		t.Fatal("did not accept retry once capacity returned")
	}
	if j := <-jobs; j.key != p || j.snap == p || j.snap == nil || j.w != 192 || j.ver != p.Version {
		t.Fatal("invalid retry job")
	}
}
