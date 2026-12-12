//go:build tabletdebug && (android || tabletpreview)

package diagnostics

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

const displayPhases = 4

var displayLabels = [displayPhases]string{"unscoped", "settings_scroll", "pdf_scroll", "pdf_zoom"}

// The platform driver never calls into the recorder. Calls are serialized by mu.
type DisplayRecorder interface {
	Start()
	Phase(int)
	Stop() string
}

var displayDriver DisplayRecorder

func SetDisplayRecorder(d DisplayRecorder) {
	mu.Lock()
	defer mu.Unlock()
	displayDriver = d
}

func displayPhase(screen string, flags uint16) int {
	const movement = 1 | 32 | 64
	switch screen {
	case "settings", "settings-overlay":
		if flags&movement != 0 {
			return 1
		}
	case "pdf":
		if flags&128 != 0 {
			return 3
		}
		if flags&movement != 0 && flags&2 == 0 {
			return 2
		}
	}
	return 0
}

func (r *recording) writeDisplay(b *bytes.Buffer) {
	if r.resourcesOnly {
		return
	}
	fmt.Fprintln(b, "android_window_frame_metrics: Window/UI renderer samples only. Gio uses a separate SurfaceView; they do not measure PDF surface presentation, displayed FPS or S Pen latency. Attribution uses intended-vsync timestamp versus approximate interaction phases.")
	fmt.Fprintln(b, "display_mode_millihz: observed Android refresh mode, not measured frame delivery. Zero means unavailable; deadline misses count only frames with Android-reported deadlines. Callback drops are not dropped presentation frames.")
	rows := strings.Split(strings.TrimSpace(r.displayReport), "\n")
	if len(rows) != displayPhases {
		fmt.Fprintln(b, "android_window_frame_metrics_status=unavailable")
		return
	}
	var values [displayPhases][7]int64
	for i, row := range rows {
		fields := strings.Split(row, "\t")
		if len(fields) != len(values[i]) {
			fmt.Fprintln(b, "android_window_frame_metrics_status=unavailable")
			return
		}
		for j, s := range fields {
			v, err := strconv.ParseInt(s, 10, 64)
			if err != nil || v < 0 {
				fmt.Fprintln(b, "android_window_frame_metrics_status=unavailable")
				return
			}
			values[i][j] = v
		}
	}
	fmt.Fprintln(b, "phase,window_frames,deadline_frames,deadline_misses,max_total_us,callback_drops,min_display_mode_millihz,max_display_mode_millihz")
	for i, row := range values {
		fmt.Fprintf(b, "%s,%d,%d,%d,%d,%d,%d,%d\n", displayLabels[i], row[0], row[1], row[2], row[3], row[4], row[5], row[6])
	}
}
