package service

import (
	"encoding/json"
	"os"
	"sync"
	"time"
)

var perfStart = time.Now()

var allowedPerfMarks = map[string]bool{
	"process_start":  true,
	"ui_ready":       true,
	"domain_click":   true,
	"records_loaded": true,
	"filter_change":  true,
	"table_painted":  true,
	"line_tree_open": true,
}

var (
	perfMu      sync.Mutex
	uiReadyOnce sync.Once
)

type perfLine struct {
	Name      string  `json:"name"`
	ElapsedMS float64 `json:"elapsed_ms"`
	UnixNano  int64   `json:"unix_nano"`
}

// PerfMark 仅在 ANYZONE_PERF=1 时向标准输出写入一条脱敏性能标记。
func (a *App) PerfMark(name string) {
	if os.Getenv("ANYZONE_PERF") != "1" {
		return
	}
	if !allowedPerfMarks[name] {
		return
	}
	line, err := json.Marshal(perfLine{
		Name:      name,
		ElapsedMS: float64(time.Since(perfStart).Microseconds()) / 1000,
		UnixNano:  time.Now().UnixNano(),
	})
	if err != nil {
		return
	}
	perfMu.Lock()
	defer perfMu.Unlock()
	_, _ = os.Stdout.Write(append(line, '\n'))
}

// MarkUIReady 在当前进程中仅第一次记录 ui_ready 标记。
func (a *App) MarkUIReady() {
	if os.Getenv("ANYZONE_PERF") != "1" {
		return
	}
	uiReadyOnce.Do(func() {
		a.PerfMark("ui_ready")
	})
}
