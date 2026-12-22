package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"
)

func itoa(n int) string { return strconv.Itoa(n) }

// Outage is one logged dropout. End is nil while it's still happening.
type Outage struct {
	ID           int64             `json:"id"`
	Start        time.Time         `json:"start"`
	End          *time.Time        `json:"end,omitempty"`
	LastSeen     time.Time         `json:"lastSeen"`
	Cause        Cause             `json:"cause"`
	CauseSeconds map[Cause]float64 `json:"causeSeconds,omitempty"`
	Gateway      string            `json:"gateway,omitempty"`
	Note         string            `json:"note,omitempty"`
	LinkLost     bool              `json:"linkLost,omitempty"`
}

// Duration returns the outage length, measured to now if it's still open.
func (o Outage) Duration(now time.Time) time.Duration {
	end := now
	if o.End != nil {
		end = *o.End
	}
	if d := end.Sub(o.Start); d > 0 {
		return d
	}
	return 0
}

type stateFile struct {
	Version       int                `json:"version"`
	NextID        int64              `json:"nextId"`
	Outages       []*Outage          `json:"outages"`
	Days          map[string]float64 `json:"monitoredSecondsByDay"`
	KnownGateways []string           `json:"knownGateways"`
	NotifyOff     bool               `json:"notifyOff"`
	Theme         string             `json:"theme"`
}

// Store keeps history in one JSON file on this PC.
type Store struct {
	mu         sync.Mutex
	path       string
	data       stateFile
	lastSave   time.Time
	lastBackup time.Time
	recovered  string
	problem    string // why history couldn't be opened or saved at startup
	noSave     bool   // don't write: the history file exists but couldn't be read
}

// backupEvery is how often a second copy of history is written, so a file damaged by a
// power cut or a failing disk can be replaced from it.
const backupEvery = time.Hour

// writeFileSynced replaces a file through a temporary copy that's flushed to disk first,
// so a power cut leaves either the old file or the new one, never half of one.
//
// If the rename fails, it tries a move that may copy, then writes the file in place. The
// last step is less safe in a power cut, but it beats losing the save.
func writeFileSynced(path string, data []byte) error {
	tmp := path + ".tmp"
	err := writeSynced(tmp, data)
	if err == nil {
		if err = renameFile(tmp, path); err == nil {
			return nil
		}
		if ferr := moveFallback(tmp, path); ferr == nil {
			log.Printf("saved %s by copying after rename failed: %v", filepath.Base(path), err)
			return nil
		}
	}
	_ = os.Remove(tmp)
	if derr := writeSynced(path, data); derr != nil {
		return fmt.Errorf("couldn't save %s: %v (writing in place also failed: %v)", filepath.Base(path), err, derr)
	}
	log.Printf("saved %s in place after the safe save failed: %v", filepath.Base(path), err)
	return nil
}

// renameFile and moveFallback are variables so tests can make them fail.
var (
	renameFile   = os.Rename
	moveFallback = replaceFile
)

func writeSynced(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func loadState(path string) (stateFile, error) {
	var loaded stateFile
	raw, err := os.ReadFile(path)
	if err != nil {
		return loaded, err
	}
	if err := json.Unmarshal(raw, &loaded); err != nil {
		return loaded, err
	}
	if loaded.Version < 1 {
		return loaded, fmt.Errorf("%s has no history", filepath.Base(path))
	}
	return loaded, nil
}

// Recovered says when history was restored from the backup copy, or nothing.
func (s *Store) Recovered() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.recovered
}

// Problem describes why history couldn't be opened or saved at startup, or nothing.
// DropTrace still runs, logging to memory, when this is set.
func (s *Store) Problem() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.problem
}

// OpenStore loads history, closing any outage left open by a crash or shutdown. It
// always returns a usable store: if the file can't be read or saved, DropTrace starts
// with what it has, and Problem says why. The error is only for the log.
func OpenStore(dir string) (*Store, error) {
	s := &Store{path: filepath.Join(dir, "history.json")}
	s.data = stateFile{Version: 1, NextID: 1, Days: map[string]float64{}}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		s.noSave = true
		s.problem = "DropTrace can't create its data folder, so this session's history won't be saved."
		return s, err
	}
	loaded, err := loadState(s.path)
	switch {
	case err == nil:
		s.data = loaded
	case os.IsNotExist(err):
	case errors.Is(err, os.ErrPermission):
		// Never save over a history file that exists but couldn't be read.
		s.noSave = true
		s.problem = "DropTrace can't read its history file, so it started with empty history and won't save over it."
		return s, err
	default:
		// Keep the damaged file instead of overwriting someone's history, and fall back to
		// the backup copy when there is one.
		_ = os.Rename(s.path, fmt.Sprintf("%s.damaged-%d", s.path, time.Now().Unix()))
		if backup, berr := loadState(s.path + ".bak"); berr == nil {
			s.data = backup
			when := "an earlier copy"
			if st, serr := os.Stat(s.path + ".bak"); serr == nil {
				when = st.ModTime().Local().Format("Jan 2 at 3:04 PM")
			}
			s.recovered = when
		}
	}
	if s.data.Days == nil {
		s.data.Days = map[string]float64{}
	}
	if s.data.NextID < 1 {
		s.data.NextID = 1
	}
	for _, o := range s.data.Outages {
		if o.End == nil {
			end := o.LastSeen
			o.End = &end
			o.Note = noteInterrupted
			o.Cause = primaryCause(o)
		}
	}
	if err := s.Save(); err != nil {
		s.problem = "DropTrace can't save its history right now. It will keep trying."
		return s, err
	}
	return s, nil
}

func primaryCause(o *Outage) Cause {
	// After a cable comes back, the router takes a while to answer again. That wait is part
	// of the same event, and on a short unplug it can last longer than the unplug itself.
	if o.LinkLost {
		return CausePC
	}
	best, bestSecs := o.Cause, -1.0
	// Fixed order keeps ties from changing between runs.
	for _, c := range []Cause{o.Cause, CauseISP, CauseRouter, CausePC, CauseDNS, CauseUnclear} {
		if secs, ok := o.CauseSeconds[c]; ok && secs > bestSecs {
			best, bestSecs = c, secs
		}
	}
	return best
}

// Save writes history atomically so a crash can't leave half a file.
func (s *Store) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked()
}

func (s *Store) saveLocked() error {
	if s.noSave {
		return nil
	}
	raw, err := json.MarshalIndent(s.data, "", " ")
	if err != nil {
		return err
	}
	if err := writeFileSynced(s.path, raw); err != nil {
		return err
	}
	s.lastSave = time.Now()
	if s.lastSave.Sub(s.lastBackup) >= backupEvery {
		if writeFileSynced(s.path+".bak", raw) == nil {
			s.lastBackup = s.lastSave
		}
	}
	return nil
}

func (s *Store) saveSoonLocked(maxAge time.Duration) {
	if time.Since(s.lastSave) >= maxAge {
		_ = s.saveLocked()
	}
}

// RememberGateway records that this router has answered at least once.
func (s *Store) RememberGateway(ip string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, g := range s.data.KnownGateways {
		if g == ip {
			return
		}
	}
	s.data.KnownGateways = append(s.data.KnownGateways, ip)
	_ = s.saveLocked()
}

// GatewayKnown reports whether this router has ever answered.
func (s *Store) GatewayKnown(ip string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, g := range s.data.KnownGateways {
		if g == ip {
			return true
		}
	}
	return false
}

// AddMonitored adds time the app was really watching the connection.
func (s *Store) AddMonitored(at time.Time, d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Days[at.Local().Format("2006-01-02")] += d.Seconds()
	s.saveSoonLocked(time.Minute)
}

// AddOutage stores a newly opened outage.
func (s *Store) AddOutage(o *Outage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o.ID = s.data.NextID
	s.data.NextID++
	s.data.Outages = append(s.data.Outages, o)
	_ = s.saveLocked()
}

// AddCauseTime adds time to one cause of an open outage.
func (s *Store) AddCauseTime(o *Outage, c Cause, d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o.CauseSeconds[c] += d.Seconds()
}

// MarkLinkLost records that this PC's network adapter lost its link during an outage.
func (s *Store) MarkLinkLost(o *Outage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o.LinkLost = true
}

// TouchOutage updates when an open outage was last seen.
func (s *Store) TouchOutage(o *Outage, at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o.LastSeen = at
	s.saveSoonLocked(15 * time.Second)
}

// CloseOutage ends an outage and sets its final cause.
func (s *Store) CloseOutage(o *Outage, end time.Time, note string) Outage {
	s.mu.Lock()
	defer s.mu.Unlock()
	if end.Before(o.Start) {
		end = o.Start
	}
	o.End, o.Note, o.Cause = &end, note, primaryCause(o)
	_ = s.saveLocked()
	return *o
}

// Snapshot returns a safe copy of an outage.
func (s *Store) Snapshot(o *Outage) Outage {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := *o
	c.Cause = primaryCause(o)
	c.CauseSeconds = nil
	return c
}

// Outages returns outages overlapping [from, now], newest first.
func (s *Store) Outages(from time.Time) []Outage {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Outage{}
	for _, o := range s.data.Outages {
		if o.End == nil || !o.End.Before(from) {
			c := *o
			c.CauseSeconds = nil
			if o.End == nil {
				c.Cause = primaryCause(o)
			}
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start.After(out[j].Start) })
	return out
}

// Stats summarizes a period.
type Stats struct {
	Days             int           `json:"days"`
	MonitoredSeconds float64       `json:"monitoredSeconds"`
	DowntimeSeconds  float64       `json:"downtimeSeconds"`
	LongestSeconds   float64       `json:"longestSeconds"`
	Count            int           `json:"count"`
	UptimePercent    *float64      `json:"uptimePercent"`
	ByCause          map[Cause]int `json:"byCause"`
}

// StatsFor calculates totals for the last n days, counting only monitored time.
func (s *Store) StatsFor(days int, now time.Time) Stats {
	from := now.Add(-time.Duration(days) * 24 * time.Hour)
	st := Stats{Days: days, ByCause: map[Cause]int{}}
	for _, o := range s.Outages(from) {
		start := o.Start
		if start.Before(from) {
			start = from
		}
		end := now
		if o.End != nil {
			end = *o.End
		}
		secs := end.Sub(start).Seconds()
		if secs < 0 {
			secs = 0
		}
		st.Count++
		st.ByCause[o.Cause]++
		st.DowntimeSeconds += secs
		if secs > st.LongestSeconds {
			st.LongestSeconds = secs
		}
	}
	st.MonitoredSeconds = s.monitoredSince(from, now)
	if st.DowntimeSeconds > st.MonitoredSeconds {
		// Outage times can exceed logged time just after startup.
		st.MonitoredSeconds = st.DowntimeSeconds
	}
	if st.MonitoredSeconds > 0 {
		pct := 100 * (1 - st.DowntimeSeconds/st.MonitoredSeconds)
		st.UptimePercent = &pct
	}
	return st
}

func (s *Store) monitoredSince(from, now time.Time) float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	first := from.Local().Format("2006-01-02")
	total := 0.0
	for day, secs := range s.data.Days {
		if day >= first {
			total += secs
		}
	}
	if limit := now.Sub(from).Seconds(); total > limit {
		total = limit
	}
	return total
}

// DayCoverage returns monitored seconds for each local date since from.
func (s *Store) DayCoverage(from time.Time) map[string]float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	first := from.Local().Format("2006-01-02")
	out := map[string]float64{}
	for d, v := range s.data.Days {
		if d >= first {
			out[d] = v
		}
	}
	return out
}

// Clear deletes all outage and monitoring history.
// MonitoredDays counts the days DropTrace has logged anything.
func (s *Store) MonitoredDays() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, secs := range s.data.Days {
		if secs > 0 {
			n++
		}
	}
	return n
}

func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := s.data.Outages[:0]
	for _, o := range s.data.Outages {
		if o.End == nil { // an outage in progress stays linked to the monitor
			kept = append(kept, o)
		}
	}
	s.data.Outages = kept
	s.data.Days = map[string]float64{}
	return s.saveLocked()
}

// NotifyEnabled reports whether outage-ended notifications are on.
func (s *Store) NotifyEnabled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.data.NotifyOff
}

// SetNotify turns outage-ended notifications on or off.
func (s *Store) SetNotify(on bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.NotifyOff = !on
	return s.saveLocked()
}

const (
	ThemeSystem = "system"
	ThemeLight  = "light"
	ThemeDark   = "dark"
	ThemeDim    = "dim" // dark, with the color across the top turned down
)

func normalizeTheme(v string) string {
	switch v {
	case ThemeLight, ThemeDark, ThemeDim, ThemeSystem:
		return v
	default:
		return ThemeSystem
	}
}

// Theme returns the saved appearance choice ("system", "light", "dark" or "dim").
func (s *Store) Theme() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return normalizeTheme(s.data.Theme)
}

// SetTheme saves the appearance choice ("system", "light", "dark" or "dim").
func (s *Store) SetTheme(theme string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Theme = normalizeTheme(theme)
	return s.saveLocked()
}

// importLegacyHistory copies history.json (and its backup) from the folder older versions
// used into the package's own folder, the first time a Store install starts there. It
// never overwrites history that's already in the new folder and never deletes the old
// copy, so going back to an older version still finds it.
func importLegacyHistory(oldDir, newDir string) (bool, error) {
	if oldDir == "" || newDir == "" || filepath.Clean(oldDir) == filepath.Clean(newDir) {
		return false, nil
	}
	newPath := filepath.Join(newDir, "history.json")
	if _, err := os.Stat(newPath); !os.IsNotExist(err) {
		return false, nil // already there, or unknown: leave it alone
	}
	raw, err := os.ReadFile(filepath.Join(oldDir, "history.json"))
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := os.MkdirAll(newDir, 0o755); err != nil {
		return false, err
	}
	if err := writeFileSynced(newPath, raw); err != nil {
		return false, err
	}
	if bak, err := os.ReadFile(filepath.Join(oldDir, "history.json.bak")); err == nil {
		_ = writeFileSynced(newPath+".bak", bak)
	}
	return true, nil
}

// migrateOldData moves history from the app's previous name. It never overwrites
// existing DropTrace data.
func migrateOldData(oldDir, newDir string) error {
	if oldDir == "" {
		return nil
	}
	if _, err := os.Stat(filepath.Join(newDir, "history.json")); err == nil {
		return nil
	}
	if _, err := os.Stat(filepath.Join(oldDir, "history.json")); err != nil {
		return nil
	}
	if entries, err := os.ReadDir(newDir); err == nil {
		if len(entries) > 0 {
			return fmt.Errorf("%s already has files", newDir)
		}
		if err := os.Remove(newDir); err != nil {
			return err
		}
	}
	return os.Rename(oldDir, newDir)
}
