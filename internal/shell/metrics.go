package shell

import (
	"log"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
)

// startIdleTrimmer releases dead heap only after the UI has been quiet for a
// few seconds. It never runs during interaction, so it cannot cause a hitch;
// it keeps the idle footprint flat instead of waiting for a full heap.
func (a *App) startIdleTrimmer() {
	go func() {
		t := time.NewTicker(4 * time.Second)
		defer t.Stop()
		var lastTrim time.Time
		for range t.C {
			last := time.Unix(0, a.lastFrame.Load())
			if time.Since(last) > 4*time.Second && time.Since(lastTrim) > 30*time.Second {
				debug.FreeOSMemory()
				lastTrim = time.Now()
			}
		}
	}()
}

func (a *App) startMetrics() {
	if !a.debug {
		return
	}
	go func() {
		t := time.NewTicker(5 * time.Second)
		defer t.Stop()
		for range t.C {
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			log.Printf("mem: heap=%s sys=%s stack=%s goroutines=%d rss=%s",
				mb(m.HeapAlloc), mb(m.Sys), mb(m.StackInuse), runtime.NumGoroutine(), rss())
		}
	}()
}

func mb(b uint64) string {
	return strconv.FormatFloat(float64(b)/(1024*1024), 'f', 1, 64) + "MB"
}

func rss() string {
	if runtime.GOOS != "linux" {
		return "n/a"
	}
	b, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return "n/a"
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "VmRSS:") {
			f := strings.Fields(line)
			if len(f) >= 2 {
				kb, _ := strconv.Atoi(f[1])
				return strconv.FormatFloat(float64(kb)/1024, 'f', 1, 64) + "MB"
			}
		}
	}
	return "n/a"
}
