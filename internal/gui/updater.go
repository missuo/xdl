package gui

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

const (
	updateStateFile       = "updater.json"
	updateInterval        = 24 * time.Hour
	updateFirstCheckDelay = 10 * time.Second
	updateRetryDelay      = time.Hour
	githubReleasesURL     = "https://github.com/missuo/xdl/releases"
)

type updatePhase int

const (
	updateIdle updatePhase = iota
	updateChecking
	updateUpToDate
	updateAvailable
	updateDownloading
	updateInstalling
	updateReady
	updateError
	updateUnavailable
)

// updateRelease describes a newer signed version found by mygo.Updater.
type updateRelease struct {
	Version string
	Notes   string
	Date    time.Time
	Install func(ctx context.Context, progress func(downloaded, total int64)) error
}

// updatePrefs matches MyGo's updater.json schema so users upgrading keep
// their existing preferences and skipped version.
type updatePrefs struct {
	AutomaticChecks    *bool     `json:"automaticChecks,omitempty"`
	AutomaticDownloads bool      `json:"automaticDownloads,omitempty"`
	SkippedVersion     string    `json:"skippedVersion,omitempty"`
	LastCheck          time.Time `json:"lastCheck,omitempty"`
}

// updateSnapshot is an immutable view of the updater state for rendering.
type updateSnapshot struct {
	Phase              updatePhase
	Enabled            bool
	IsDev              bool
	AutomaticChecks    bool
	AutomaticDownloads bool
	SkippedVersion     string
	LastCheck          time.Time

	Version    string
	Notes      string
	Date       time.Time
	Downloaded int64
	Total      int64
	SpeedBPS   float64

	ErrTitle  string
	ErrDetail string
	ErrStage  string // "check" or "install"
}

// updateController manages background & manual update checks, signed downloads,
// and state persistence directly on top of mygo.Updater.
type updateController struct {
	enabledFn  func() bool
	isDevFn    func() bool
	checkFn    func(ctx context.Context) (*updateRelease, error)
	relaunchFn func()
	stateDirFn func() (string, error)
	nowFn      func() time.Time

	onChange          func()
	onBackgroundFound func(ver string, ready bool)

	mu            sync.Mutex
	loaded        bool
	started       bool
	launchChecked bool
	file          string
	prefs         updatePrefs
	phase         updatePhase
	rel           *updateRelease
	downloaded    int64
	total         int64
	dlStart       time.Time
	speedBPS      float64
	errTitle      string
	errDetail     string
	errStage      string
	failedAt      time.Time
	cancel        context.CancelFunc
	timer         *time.Timer
	opID          uint64
}

func newUpdateController(onChange func(), onBackgroundFound func(ver string, ready bool)) *updateController {
	return &updateController{
		enabledFn: mygo.Updater.Enabled,
		isDevFn:   mygo.IsDev,
		checkFn: func(ctx context.Context) (*updateRelease, error) {
			up, err := mygo.Updater.Check(ctx)
			if err != nil || up == nil {
				return nil, err
			}
			return &updateRelease{
				Version: up.Version,
				Notes:   up.Notes,
				Date:    up.Date,
				Install: up.Install,
			}, nil
		},
		relaunchFn: mygo.App.Relaunch,
		stateDirFn: func() (string, error) { return mygo.App.Path(mygo.PathUserData) },
		nowFn:      time.Now,
		onChange:   onChange,
		onBackgroundFound: onBackgroundFound,
	}
}

// Start loads saved preferences and arms background update checks.
func (u *updateController) Start() {
	u.load()
	u.mu.Lock()
	u.started = true
	u.mu.Unlock()
	if !u.enabledFn() {
		return
	}
	mygo.Power.OnResume(func() { u.schedule() })
	u.schedule()
}

// Stop cancels any pending timer or in-flight operation.
func (u *updateController) Stop() {
	u.mu.Lock()
	if u.timer != nil {
		u.timer.Stop()
		u.timer = nil
	}
	cancel := u.cancel
	u.cancel = nil
	u.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (u *updateController) load() {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.loaded {
		return
	}
	u.loaded = true
	if u.stateDirFn == nil {
		return
	}
	dir, err := u.stateDirFn()
	if err != nil || dir == "" {
		return
	}
	u.file = filepath.Join(dir, updateStateFile)
	if data, err := os.ReadFile(u.file); err == nil {
		_ = json.Unmarshal(data, &u.prefs)
	}
}

// saveLocked writes prefs atomically; caller holds u.mu.
func (u *updateController) saveLocked() {
	if u.file == "" {
		return
	}
	data, err := json.MarshalIndent(u.prefs, "", "  ")
	if err != nil {
		return
	}
	tmp := u.file + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err == nil {
		_ = os.Rename(tmp, u.file)
	}
}

func (u *updateController) autoChecksLocked() bool {
	if u.prefs.AutomaticChecks != nil {
		return *u.prefs.AutomaticChecks
	}
	return true
}

func (u *updateController) notify() {
	if u.onChange != nil {
		u.onChange()
	}
}

// Snapshot returns a consistent copy of the updater state for UI rendering.
func (u *updateController) Snapshot() updateSnapshot {
	u.load()
	u.mu.Lock()
	defer u.mu.Unlock()
	s := updateSnapshot{
		Phase:              u.phase,
		Enabled:            u.enabledFn(),
		IsDev:              u.isDevFn(),
		AutomaticChecks:    u.autoChecksLocked(),
		AutomaticDownloads: u.prefs.AutomaticDownloads,
		SkippedVersion:     u.prefs.SkippedVersion,
		LastCheck:          u.prefs.LastCheck,
		Downloaded:         u.downloaded,
		Total:              u.total,
		SpeedBPS:           u.speedBPS,
		ErrTitle:           u.errTitle,
		ErrDetail:          u.errDetail,
		ErrStage:           u.errStage,
	}
	if u.rel != nil {
		s.Version = u.rel.Version
		s.Notes = u.rel.Notes
		s.Date = u.rel.Date
	}
	return s
}

func (u *updateController) SetAutomaticChecks(on bool) {
	u.load()
	u.mu.Lock()
	u.prefs.AutomaticChecks = &on
	u.saveLocked()
	u.mu.Unlock()
	u.schedule()
	u.notify()
}

func (u *updateController) SetAutomaticDownloads(on bool) {
	u.load()
	u.mu.Lock()
	u.prefs.AutomaticDownloads = on
	u.saveLocked()
	u.mu.Unlock()
	u.notify()
}

func (u *updateController) ResetSkipped() {
	u.load()
	u.mu.Lock()
	u.prefs.SkippedVersion = ""
	u.saveLocked()
	u.mu.Unlock()
	u.notify()
}

func (u *updateController) schedule() {
	u.load()
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.timer != nil {
		u.timer.Stop()
		u.timer = nil
	}
	if !u.started || !u.enabledFn() || !u.autoChecksLocked() {
		return
	}
	if u.phase == updateChecking || u.phase == updateDownloading || u.phase == updateInstalling || u.phase == updateReady {
		return
	}
	wait := updateFirstCheckDelay
	if u.launchChecked {
		now := u.nowFn()
		last := u.prefs.LastCheck
		if last.After(now) {
			last = now
		}
		due := last.Add(updateInterval)
		if !u.failedAt.IsZero() {
			if retry := u.failedAt.Add(updateRetryDelay); retry.After(due) {
				due = retry
			}
		}
		wait = max(due.Sub(now), updateFirstCheckDelay)
	}
	u.timer = time.AfterFunc(wait, func() { u.check(false) })
}

// CheckNow starts a user-initiated check unless an update is already available,
// downloading, installing, or ready.
func (u *updateController) CheckNow() {
	u.check(true)
}

func (u *updateController) check(user bool) {
	u.load()
	u.mu.Lock()
	if !user && (u.phase == updateChecking || u.phase == updateDownloading || u.phase == updateInstalling || u.phase == updateReady) {
		u.mu.Unlock()
		return
	}
	if user && (u.phase == updateChecking || u.phase == updateAvailable || u.phase == updateDownloading || u.phase == updateInstalling || u.phase == updateReady) {
		u.mu.Unlock()
		u.notify()
		return
	}
	if !u.enabledFn() {
		if user {
			u.phase = updateUnavailable
			u.errTitle, u.errDetail, u.errStage = "", "", ""
		}
		u.mu.Unlock()
		if user {
			u.notify()
		}
		return
	}
	if u.timer != nil {
		u.timer.Stop()
		u.timer = nil
	}
	u.launchChecked = true
	ctx, cancel := context.WithCancel(context.Background())
	u.cancel = cancel
	u.opID++
	id := u.opID
	u.phase = updateChecking
	u.errTitle, u.errDetail, u.errStage = "", "", ""
	u.mu.Unlock()
	u.notify()

	go func() {
		rel, err := u.checkFn(ctx)

		u.mu.Lock()
		if u.opID != id {
			u.mu.Unlock()
			return
		}
		u.cancel = nil
		if ctx.Err() != nil {
			u.phase = updateIdle
			u.mu.Unlock()
			u.schedule()
			u.notify()
			return
		}
		if err != nil {
			u.failedAt = u.nowFn()
			if user {
				u.phase = updateError
				u.errTitle = "Could not check for updates"
				u.errDetail = err.Error()
				u.errStage = "check"
			} else {
				u.phase = updateIdle
			}
			u.mu.Unlock()
			u.schedule()
			u.notify()
			return
		}

		u.failedAt = time.Time{}
		u.prefs.LastCheck = u.nowFn()
		u.saveLocked()

		if rel == nil {
			u.rel = nil
			if user {
				u.phase = updateUpToDate
			} else {
				u.phase = updateIdle
			}
			u.mu.Unlock()
			u.schedule()
			u.notify()
			return
		}

		skipped := !user && u.prefs.SkippedVersion == rel.Version
		if skipped {
			u.phase = updateIdle
			u.mu.Unlock()
			u.schedule()
			u.notify()
			return
		}

		u.rel = rel
		u.phase = updateAvailable
		autoDL := !user && u.prefs.AutomaticDownloads
		ver := rel.Version
		u.mu.Unlock()
		u.notify()

		if autoDL {
			u.install(false)
			return
		}
		if !user && u.onBackgroundFound != nil {
			u.onBackgroundFound(ver, false)
		}
	}()
}

// Install downloads, verifies, and stages the available update.
func (u *updateController) Install() {
	u.install(true)
}

func (u *updateController) install(user bool) {
	u.mu.Lock()
	rel := u.rel
	if rel == nil || rel.Install == nil {
		u.mu.Unlock()
		return
	}
	if u.phase == updateDownloading || u.phase == updateInstalling || u.phase == updateReady {
		u.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	u.cancel = cancel
	u.opID++
	id := u.opID
	u.phase = updateDownloading
	u.downloaded, u.total, u.speedBPS = 0, 0, 0
	u.dlStart = u.nowFn()
	u.errTitle, u.errDetail, u.errStage = "", "", ""
	u.mu.Unlock()
	u.notify()

	go func() {
		err := rel.Install(ctx, func(downloaded, total int64) {
			u.mu.Lock()
			if u.opID != id {
				u.mu.Unlock()
				return
			}
			u.downloaded = downloaded
			u.total = total
			if elapsed := u.nowFn().Sub(u.dlStart).Seconds(); elapsed > 0.25 && downloaded > 0 {
				u.speedBPS = float64(downloaded) / elapsed
			}
			if total > 0 && downloaded >= total {
				u.phase = updateInstalling
			} else {
				u.phase = updateDownloading
			}
			u.mu.Unlock()
			u.notify()
		})

		u.mu.Lock()
		if u.opID != id {
			u.mu.Unlock()
			return
		}
		u.cancel = nil
		if ctx.Err() != nil {
			// Restore available state cleanly after cancel.
			u.phase = updateAvailable
			u.downloaded, u.total, u.speedBPS = 0, 0, 0
			u.mu.Unlock()
			u.notify()
			return
		}
		if err != nil {
			if user {
				u.phase = updateError
				u.errTitle = "Update installation failed"
				u.errDetail = err.Error()
				u.errStage = "install"
			} else {
				u.phase = updateAvailable
			}
			u.mu.Unlock()
			u.notify()
			return
		}
		u.phase = updateReady
		ver := rel.Version
		u.mu.Unlock()
		u.notify()

		if !user && u.onBackgroundFound != nil {
			u.onBackgroundFound(ver, true)
		}
	}()
}

// Cancel aborts an active check or download. Installing cannot be canceled.
func (u *updateController) Cancel() {
	u.mu.Lock()
	if u.phase != updateChecking && u.phase != updateDownloading {
		u.mu.Unlock()
		return
	}
	cancel := u.cancel
	u.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Retry repeats the failed check or install.
func (u *updateController) Retry() {
	u.mu.Lock()
	stage := u.errStage
	hasRel := u.rel != nil
	u.mu.Unlock()
	if stage == "install" && hasRel {
		u.install(true)
		return
	}
	u.check(true)
}

// Skip ignores the currently offered version for automatic background checks.
func (u *updateController) Skip() string {
	u.load()
	u.mu.Lock()
	ver := ""
	if u.rel != nil {
		ver = u.rel.Version
		u.prefs.SkippedVersion = ver
		u.saveLocked()
	}
	u.rel = nil
	u.phase = updateIdle
	u.mu.Unlock()
	u.schedule()
	u.notify()
	return ver
}

// Relaunch exits and opens the newly installed version.
func (u *updateController) Relaunch() {
	if u.relaunchFn != nil {
		u.relaunchFn()
	}
}

// ErrUpdateCanceled is returned by fake update installs on cancel in tests.
var ErrUpdateCanceled = errors.New("update canceled")
