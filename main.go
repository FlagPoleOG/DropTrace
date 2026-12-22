// DropTrace logs internet dropouts and shows where each one most likely happened.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"
)

// Version and DonateURL can be set when building, for example:
// go build -ldflags "-X main.DonateURL=https://ko-fi.com/yourname"
var (
	Version   = "0.4.2"
	DonateURL = ""
	// ProStoreURL opens DropTrace Pro's Microsoft Store page.
	ProStoreURL = "ms-windows-store://pdp/?ProductId=9PDG877VL6GP"
	// FeedbackURL opens the feedback form with DropTrace already picked.
	FeedbackURL = "https://secondshift.software/feedback/?app=droptrace"
	// MoreAppsURL opens the Second Shift Software site.
	MoreAppsURL = "https://secondshift.software"
)

// Links for rating DropTrace and sending feedback. The app itself sends nothing.
const (
	StoreID      = "9P0S0B1RCX70"
	ReviewURL    = "ms-windows-store://review/?ProductId=" + StoreID
	SupportEmail = "support@secondshift.software"
)

// FeedbackMailto opens a new email to support with the app and version in the subject.
// Nothing else goes in it: no history, no addresses.
func FeedbackMailto() string {
	subject := "DropTrace " + Version + " feedback"
	return "mailto:" + SupportEmail + "?subject=" + strings.ReplaceAll(subject, " ", "%20")
}

// PlatformUI is the app window and tray icon.
type PlatformUI interface {
	Run()
	Update(st Status, points []CheckPoint)
	WindowVisible() bool
	Notify(title, body string)
}

func main() {
	debug.SetGCPercent(50) // keeps memory low for an app that runs all day
	background := false
	for _, a := range os.Args[1:] {
		if a == "--background" {
			background = true
		}
	}
	if startedBySignIn() {
		background = true
	}
	if olderVersionRunning() {
		fatal("An older version called Dropline is still running. Right-click its tray icon, choose Exit, and then open DropTrace again.")
	}
	dir := dataDir()
	var startupNotes []string // logged once the log file is open
	if legacy := legacyDataDir(); dir != legacy && os.Getenv("DROPTRACE_DATA") == "" {
		// A Store install now keeps history in its own package folder. Bring over what
		// older versions saved in the shared folder, once, without deleting it.
		if ok, err := importLegacyHistory(legacy, dir); err != nil {
			startupNotes = append(startupNotes, "couldn't import history from "+legacy+": "+err.Error())
		} else if ok {
			startupNotes = append(startupNotes, "imported history from "+legacy)
		}
	} else if err := migrateOldData(oldDataDir(), dir); err != nil {
		startupNotes = append(startupNotes, "couldn't move old history: "+err.Error())
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		startupNotes = append(startupNotes, "couldn't create the data folder: "+err.Error())
	}
	// Windows starts sign-in apps in System32, which nothing here should treat as home.
	_ = os.Chdir(dir)
	if !acquireSingleInstance() {
		showExistingInstance(background)
		return
	}
	logPath := filepath.Join(dir, "droptrace.log")
	if st, err := os.Stat(logPath); err == nil && st.Size() > 1<<20 {
		_ = os.Remove(logPath) // start over instead of growing forever
	}
	if f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
		log.SetOutput(f)
		defer f.Close()
	}
	for _, n := range startupNotes {
		log.Print(n)
	}
	// History problems never stop DropTrace from opening: it starts with what it has.
	store, err := OpenStore(dir)
	if err != nil {
		log.Printf("history problem in %s: %v", dir, err)
	}
	refreshAutostartPath()
	if when := store.Recovered(); when != "" {
		log.Printf("history file was damaged; loaded the backup from %s", when)
	}

	mon := NewMonitor(store)
	ui := newPlatformUI(store, mon, !background)
	mon.onClose = func(o Outage) {
		if store.NotifyEnabled() {
			ui.Notify("Your connection is back",
				fmt.Sprintf("Down for %s. Likely cause: %s.", formatDuration(o.Duration(time.Now())), causeInSentence(o.Cause)))
		}
	}
	go runChecks(mon, NewChecker(newNetOps()), ui)
	if problem := store.Problem(); problem != "" {
		go func() {
			time.Sleep(5 * time.Second) // let the tray icon appear first
			ui.Notify("DropTrace history problem", problem+" Details are in droptrace.log.")
		}()
	}
	if when := store.Recovered(); when != "" {
		go func() {
			time.Sleep(5 * time.Second) // let the tray icon appear first
			ui.Notify("History restored from a backup", "The history file was damaged, possibly by a power cut. DropTrace loaded its backup copy from "+when+". The damaged file was kept in the data folder.")
		}()
	}
	ui.Run() // blocks until the person chooses Exit
	if err := store.Save(); err != nil {
		log.Printf("final save failed: %v", err)
	}
}

func runChecks(mon *Monitor, c *Checker, ui PlatformUI) {
	var points []CheckPoint
	for {
		start := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		s := c.Check(ctx, start)
		cancel()
		s.Time = start
		st := mon.Step(s)
		points = mon.Recent(points)
		ui.Update(st, points)

		wait := TrayInterval
		if ui.WindowVisible() || st.State != "online" {
			wait = VisibleInterval
		}
		if rest := wait - time.Since(start); rest > 0 {
			time.Sleep(rest)
		}
	}
}

func formatDuration(d time.Duration) string {
	secs := int(d.Round(time.Second).Seconds())
	switch {
	case secs < 60:
		return fmt.Sprintf("%ds", secs)
	case secs < 3600:
		return fmt.Sprintf("%dm %ds", secs/60, secs%60)
	case secs < 86400:
		return fmt.Sprintf("%dh %dm", secs/3600, secs%3600/60)
	}
	return fmt.Sprintf("%dd %dh", secs/86400, secs%86400/3600)
}
