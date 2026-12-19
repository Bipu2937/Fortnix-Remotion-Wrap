package pipeline

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/store"
)

// On-device automations: each one makes a video about a product on a schedule, or when new
// files land in a folder on this machine. Times are this machine's local time.

// CheckTrigger says what is wrong with a trigger, or nil.
func CheckTrigger(t store.Trigger) error {
	switch t.Type {
	case "daily", "weekly":
		if _, _, err := clock(t.At); err != nil {
			return err
		}
		if t.Type == "weekly" && (t.Weekday < 0 || t.Weekday > 6) {
			return errors.New("weekday must be 0 (Sunday) to 6 (Saturday)")
		}
	case "hours":
		if t.Hours < 1 || t.Hours > 24*30 {
			return errors.New("hours must be between 1 and 720")
		}
	case "folder":
		if strings.TrimSpace(t.Folder) == "" {
			return errors.New("give the folder to watch")
		}
		st, err := os.Stat(t.Folder)
		if err != nil || !st.IsDir() {
			return fmt.Errorf("folder %q is not on this machine", t.Folder)
		}
	case "manual":
	default:
		return errors.New("trigger type must be daily, weekly, hours, folder or manual")
	}
	return nil
}

func clock(at string) (int, int, error) {
	parts := strings.Split(strings.TrimSpace(at), ":")
	if len(parts) != 2 {
		return 0, 0, errors.New(`time must look like "09:00"`)
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, 0, errors.New(`time must look like "09:00"`)
	}
	return h, m, nil
}

// NextRun is when a schedule next fires after the given moment, or nil for folder and manual.
func NextRun(t store.Trigger, after time.Time) *time.Time {
	after = after.Local()
	var next time.Time
	switch t.Type {
	case "daily", "weekly":
		h, m, err := clock(t.At)
		if err != nil {
			return nil
		}
		next = time.Date(after.Year(), after.Month(), after.Day(), h, m, 0, 0, time.Local)
		for !next.After(after) || (t.Type == "weekly" && int(next.Weekday()) != t.Weekday) {
			next = next.AddDate(0, 0, 1)
		}
	case "hours":
		next = after.Add(time.Duration(t.Hours) * time.Hour)
	default:
		return nil
	}
	return &next
}

// FolderFiles lists the files in a folder that an automation can use, with their times.
func FolderFiles(dir string) map[string]int64 {
	out := map[string]int64{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if k := store.AssetKind(e.Name()); (k == "other" || k == "lottie") && !isTextFile(e.Name()) {
			continue
		}
		if info, err := e.Info(); err == nil {
			out[e.Name()] = info.ModTime().Unix()
		}
	}
	return out
}

func isTextFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".txt", ".csv", ".json":
		return true
	}
	return false
}

// RunAutomation makes one video now. reason says why, for the history.
func (r *Runner) RunAutomation(id, reason string) (*store.Automation, error) {
	a, err := r.st.Automation(id)
	if err != nil {
		return nil, err
	}
	run := store.AutomationRun{At: time.Now().UTC(), Reason: reason}
	if _, err := r.st.Project(a.ProjectID); err != nil {
		run.Error = "the product was deleted"
	} else {
		var pub []store.PublishRequest
		if a.AutoRender {
			pub = a.Publish
		}
		v, err := r.st.CreateVideo(a.ProjectID, store.NewVideo{Kind: a.Kind, Brief: a.Brief, Format: a.Format, Style: a.Style,
			Origin: "automation", AutoApprove: a.AutoRender, AutoPublish: pub, Output: a.Output})
		if err != nil {
			run.Error = err.Error()
		} else {
			run.VideoID = v.ID
			r.st.LogVideo(v.ID, "made by automation %q (%s)", a.Name, reason)
			r.EnqueuePlan(v.ID)
		}
	}
	now := time.Now()
	return r.st.UpdateAutomation(id, func(x *store.Automation) error {
		t := now.UTC()
		x.LastRun = &t
		x.Runs = append(x.Runs, run)
		if x.Enabled {
			x.NextRun = NextRun(x.Trigger, now)
		}
		return nil
	})
}

// importFolder copies the new files from a watched folder into the product: pictures, clips and
// audio become assets, text files become sources. It returns the names it took.
func (r *Runner) importFolder(a *store.Automation, files map[string]int64) []string {
	var names []string
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	if len(names) > 30 {
		names = names[:30]
	}
	var took []string
	for _, name := range names {
		path := filepath.Join(a.Trigger.Folder, name)
		info, err := os.Stat(path)
		if err != nil || info.Size() > 200<<20 {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		safe, err := store.SafeName(name)
		if err != nil {
			continue
		}
		if isTextFile(name) {
			if _, err := r.st.AddSource(a.ProjectID, name, "text", "", string(data)); err == nil {
				took = append(took, name)
			}
			continue
		}
		if _, err := r.st.AddAsset(a.ProjectID, safe, data); err == nil {
			took = append(took, name)
		}
	}
	return took
}

// tickAutomations runs whatever is due. Folder automations wait until new files have not
// changed for 15 seconds, so a copy in progress is not picked up half-written.
func (r *Runner) tickAutomations(now time.Time) {
	for _, a := range r.st.Automations() {
		if !a.Enabled {
			continue
		}
		switch a.Trigger.Type {
		case "daily", "weekly", "hours":
			if a.NextRun == nil {
				_, _ = r.st.UpdateAutomation(a.ID, func(x *store.Automation) error { x.NextRun = NextRun(x.Trigger, now); return nil })
				continue
			}
			if !now.Before(*a.NextRun) {
				_, _ = r.RunAutomation(a.ID, "schedule")
			}
		case "folder":
			files := FolderFiles(a.Trigger.Folder)
			fresh := map[string]int64{}
			settled := true
			for name, mt := range files {
				if old, ok := a.Seen[name]; ok && old == mt {
					continue
				}
				if now.Unix()-mt < 15 {
					settled = false
				}
				fresh[name] = mt
			}
			if len(fresh) == 0 || !settled {
				continue
			}
			took := r.importFolder(a, fresh)
			_, _ = r.st.UpdateAutomation(a.ID, func(x *store.Automation) error {
				if x.Seen == nil {
					x.Seen = map[string]int64{}
				}
				for name, mt := range fresh {
					x.Seen[name] = mt
				}
				return nil
			})
			if len(took) > 0 {
				_, _ = r.RunAutomation(a.ID, fmt.Sprintf("%d new file%s: %s", len(took), plural(len(took)), strings.Join(took, ", ")))
			}
		}
	}
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// StartAutomations checks the automations every 20 seconds until the server stops.
func (r *Runner) StartAutomations(ctx context.Context) {
	go func() {
		t := time.NewTicker(20 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-t.C:
				r.tickAutomations(now)
			}
		}
	}()
}
