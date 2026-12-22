package gui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/missuo/xdl/internal/engine"
)

func waitUntil(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("timed out waiting for updater state")
}

func TestUpdateControllerLifecycle(t *testing.T) {
	dir := t.TempDir()
	var relaunched atomic.Bool
	rel := &updateRelease{
		Version: "2.4.0",
		Notes:   "## Highlights\n\n- **Faster downloads** with `delta` updates\n- See [notes](https://example.com)",
		Date:    time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC),
		Install: func(ctx context.Context, progress func(int64, int64)) error {
			progress(500, 1000)
			progress(1000, 1000)
			return nil
		},
	}

	u := &updateController{
		enabledFn:  func() bool { return true },
		isDevFn:    func() bool { return false },
		checkFn:    func(context.Context) (*updateRelease, error) { return rel, nil },
		relaunchFn: func() { relaunched.Store(true) },
		stateDirFn: func() (string, error) { return dir, nil },
		nowFn:      time.Now,
	}

	u.CheckNow()
	waitUntil(t, func() bool { return u.Snapshot().Phase == updateAvailable })
	snap := u.Snapshot()
	if snap.Version != "2.4.0" || snap.LastCheck.IsZero() {
		t.Fatalf("unexpected snapshot after check: %+v", snap)
	}

	// State persisted to updater.json.
	if _, err := os.Stat(filepath.Join(dir, updateStateFile)); err != nil {
		t.Fatalf("updater.json not written: %v", err)
	}

	u.Install()
	waitUntil(t, func() bool { return u.Snapshot().Phase == updateReady })

	u.Relaunch()
	if !relaunched.Load() {
		t.Fatal("expected relaunchFn to be called")
	}
}

func TestUpdateControllerSkipAndAutoDownload(t *testing.T) {
	dir := t.TempDir()
	var bgVer atomic.Value
	var bgReady atomic.Bool
	rel := &updateRelease{
		Version: "2.5.0",
		Notes:   "- New feature",
		Install: func(ctx context.Context, progress func(int64, int64)) error {
			progress(100, 100)
			return nil
		},
	}

	u := &updateController{
		enabledFn:  func() bool { return true },
		isDevFn:    func() bool { return false },
		checkFn:    func(context.Context) (*updateRelease, error) { return rel, nil },
		stateDirFn: func() (string, error) { return dir, nil },
		nowFn:      time.Now,
		onBackgroundFound: func(ver string, ready bool) {
			bgVer.Store(ver)
			bgReady.Store(ready)
		},
	}

	// Background check finds update.
	u.check(false)
	waitUntil(t, func() bool { return u.Snapshot().Phase == updateAvailable })
	if got, _ := bgVer.Load().(string); got != "2.5.0" || bgReady.Load() {
		t.Fatalf("expected background found (2.5.0, false), got (%q, %v)", got, bgReady.Load())
	}

	// Skip ignores it on subsequent background checks.
	if skipped := u.Skip(); skipped != "2.5.0" {
		t.Fatalf("Skip() = %q, want 2.5.0", skipped)
	}
	u.check(false)
	waitUntil(t, func() bool { return u.Snapshot().Phase == updateIdle })

	// ResetSkipped + AutomaticDownloads triggers silent background install.
	u.ResetSkipped()
	u.SetAutomaticDownloads(true)
	u.check(false)
	waitUntil(t, func() bool { return u.Snapshot().Phase == updateReady })
	if !bgReady.Load() {
		t.Fatal("expected background ready notification after automatic download")
	}
}

func TestUpdateControllerCancelAndRetry(t *testing.T) {
	dir := t.TempDir()
	var attempts atomic.Int32
	block := make(chan struct{})
	u := &updateController{
		enabledFn:  func() bool { return true },
		isDevFn:    func() bool { return false },
		stateDirFn: func() (string, error) { return dir, nil },
		nowFn:      time.Now,
		checkFn: func(ctx context.Context) (*updateRelease, error) {
			n := attempts.Add(1)
			if n == 1 {
				return nil, errors.New("network unreachable")
			}
			return &updateRelease{
				Version: "2.4.1",
				Install: func(ctx context.Context, progress func(int64, int64)) error {
					progress(10, 100)
					select {
					case <-ctx.Done():
						return ctx.Err()
					case <-block:
						return nil
					}
				},
			}, nil
		},
	}

	u.CheckNow()
	waitUntil(t, func() bool { return u.Snapshot().Phase == updateError })
	if u.Snapshot().ErrStage != "check" {
		t.Fatalf("ErrStage = %q, want check", u.Snapshot().ErrStage)
	}

	u.Retry()
	waitUntil(t, func() bool { return u.Snapshot().Phase == updateAvailable })

	// Cancel during download restores updateAvailable cleanly.
	u.Install()
	waitUntil(t, func() bool { return u.Snapshot().Phase == updateDownloading })
	u.Cancel()
	waitUntil(t, func() bool { return u.Snapshot().Phase == updateAvailable })
	close(block)
}

func TestUpdateControllerUnavailable(t *testing.T) {
	u := &updateController{
		enabledFn:  func() bool { return false },
		isDevFn:    func() bool { return true },
		stateDirFn: func() (string, error) { return t.TempDir(), nil },
		nowFn:      time.Now,
	}
	u.CheckNow()
	if snap := u.Snapshot(); snap.Phase != updateUnavailable || !snap.IsDev {
		t.Fatalf("unexpected unavailable snapshot: %+v", snap)
	}
}

func TestMarkdownParser(t *testing.T) {
	src := "# Title\n\nIntro with **bold**, *em*, `code`, and [link](https://x.com).\n\n" +
		"- First item\n  wrapped continuation\n- Second item\n\n" +
		"1. Step one\n2. Step two\n\n" +
		"> A quote\n\n```\nfmt.Println()\n```\n\n---\n"
	blocks := parseMarkdown(src)
	if len(blocks) != 7 {
		t.Fatalf("got %d blocks, want 7: %+v", len(blocks), blocks)
	}
	if blocks[0].kind != mdHeading || blocks[0].level != 1 {
		t.Errorf("block 0 = %+v", blocks[0])
	}
	if blocks[2].kind != mdList || blocks[2].ordered || len(blocks[2].items) != 2 {
		t.Errorf("block 2 = %+v", blocks[2])
	}
	if blocks[3].kind != mdList || !blocks[3].ordered || len(blocks[3].items) != 2 {
		t.Errorf("block 3 = %+v", blocks[3])
	}
	if blocks[4].kind != mdQuote || blocks[5].kind != mdCode || blocks[6].kind != mdRule {
		t.Errorf("tail blocks = %+v", blocks[4:])
	}
}

func TestUpdateModalStatesRender(t *testing.T) {
	cases := []struct {
		name  string
		phase updatePhase
		want  string
	}{
		{"checking", updateChecking, "Checking for Updates"},
		{"uptodate", updateUpToDate, "You're Up to Date"},
		{"available", updateAvailable, "Download & Install"},
		{"downloading", updateDownloading, "Continue in Background"},
		{"installing", updateInstalling, "Verifying Ed25519"},
		{"ready", updateReady, "Restart Now"},
		{"unavailable", updateUnavailable, "Self-Update Unavailable"},
		{"error", updateError, "Try Again"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := testApp(t)
			a.jobs = []engine.Job{{ID: "1", Username: "nasa", State: engine.StateDownloading}}
			u := &updateController{
				enabledFn:  func() bool { return tc.phase != updateUnavailable },
				isDevFn:    func() bool { return false },
				stateDirFn: func() (string, error) { return t.TempDir(), nil },
				nowFn:      time.Now,
				loaded:     true,
				phase:      tc.phase,
			}
			if tc.phase == updateAvailable || tc.phase == updateDownloading || tc.phase == updateInstalling || tc.phase == updateReady {
				u.rel = &updateRelease{Version: "2.4.0", Notes: "## Changes\n- **Improved UI**"}
				u.downloaded, u.total, u.speedBPS = 5<<20, 10<<20, 2<<20
			}
			if tc.phase == updateError {
				u.errTitle = "Could not check for updates"
				u.errDetail = "timeout"
				u.errStage = "check"
			}
			a.upd = u
			a.updateSheetOpen = true

			tt := ui.NewTester(a.view, 1060, 730)
			if !tt.HasText(tc.want) {
				t.Errorf("phase %s: missing %q in %q", tc.name, tc.want, strings.Join(tt.Texts(), " | "))
			}

			// Verify tray menu entry adapts to phase without panicking.
			label, _ := a.trayUpdateEntry()
			if label == "" {
				t.Errorf("phase %s: empty trayUpdateEntry label", tc.name)
			}
		})
	}
}
