package api

import (
	"errors"

	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/guide"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/pipeline"
	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/store"
)

// On-device automations: list, add, change, delete and run now.

type automationIn struct {
	Name       *string                 `json:"name"`
	ProjectID  *string                 `json:"projectId"`
	Enabled    *bool                   `json:"enabled"`
	Trigger    *store.Trigger          `json:"trigger"`
	Kind       *string                 `json:"kind"`
	Format     *string                 `json:"format"`
	Style      map[string]any          `json:"style"`
	Brief      *string                 `json:"brief"`
	Output     *string                 `json:"output"`
	AutoRender *bool                   `json:"autoRender"`
	Publish    *[]store.PublishRequest `json:"publish"`
}

// apply checks the fields that are set and copies them onto a.
func (s *Server) applyAutomation(a *store.Automation, in automationIn) (int, string) {
	if in.Name != nil {
		a.Name = strings.TrimSpace(*in.Name)
	}
	if in.ProjectID != nil {
		if _, err := s.st.Project(*in.ProjectID); err != nil {
			return 400, "no product with that id"
		}
		a.ProjectID = *in.ProjectID
	}
	if in.Trigger != nil {
		t := *in.Trigger
		t.Folder = strings.TrimSpace(t.Folder)
		if err := pipeline.CheckTrigger(t); err != nil {
			return 400, err.Error()
		}
		if t.Type == "folder" && (a.Trigger.Folder != t.Folder || a.Trigger.Type != "folder") {
			// Only files that arrive from now on start a video.
			a.Seen = pipeline.FolderFiles(t.Folder)
		}
		a.Trigger = t
	}
	kind, format, style := a.Kind, a.Format, a.Style
	if in.Kind != nil {
		kind = *in.Kind
	}
	if in.Format != nil {
		format = *in.Format
	}
	if in.Style != nil {
		style = cleanStyle(in.Style)
	}
	if err := checkVideoOptions(kind, format, style); err != nil {
		return 400, err.Error()
	}
	a.Kind, a.Format, a.Style = kind, format, style
	if in.Output != nil {
		if err := checkOutput(*in.Output); err != nil {
			return 400, err.Error()
		}
		a.Output = *in.Output
	}
	if in.Brief != nil {
		a.Brief = strings.TrimSpace(*in.Brief)
	}
	if in.AutoRender != nil {
		a.AutoRender = *in.AutoRender
	}
	if in.Publish != nil {
		ig := s.st.Integrations()
		for _, p := range *in.Publish {
			found := false
			for _, acc := range ig.Accounts {
				if acc.ID == p.AccountID {
					found = true
				}
			}
			if !found {
				return 400, "no account with id " + p.AccountID
			}
		}
		a.Publish = *in.Publish
	}
	if len(a.Publish) > 0 && !a.AutoRender {
		return 400, "posting needs \"approve and render on its own\" turned on"
	}
	if in.Enabled != nil {
		a.Enabled = *in.Enabled
	}
	if a.Enabled {
		a.NextRun = pipeline.NextRun(a.Trigger, time.Now())
	} else {
		a.NextRun = nil
	}
	return 0, ""
}

// automationView adds each run's video status, so the history shows how it went.
func (s *Server) automationView(a *store.Automation) map[string]any {
	runs := make([]map[string]any, 0, len(a.Runs))
	for i := len(a.Runs) - 1; i >= 0; i-- {
		run := a.Runs[i]
		m := map[string]any{"at": run.At, "reason": run.Reason, "videoId": run.VideoID, "error": run.Error}
		if run.VideoID != "" {
			if v, err := s.st.Video(run.VideoID); err == nil {
				m["status"] = v.Status
			} else {
				m["status"] = "deleted"
			}
		}
		runs = append(runs, m)
	}
	product := ""
	if p, err := s.st.Project(a.ProjectID); err == nil {
		product = p.Name
	}
	return map[string]any{"id": a.ID, "name": a.Name, "projectId": a.ProjectID, "product": product, "enabled": a.Enabled, "trigger": a.Trigger,
		"kind": a.Kind, "format": a.Format, "style": a.Style, "brief": a.Brief, "output": a.Output, "autoRender": a.AutoRender,
		"publish": a.Publish, "createdAt": a.CreatedAt, "lastRun": a.LastRun, "nextRun": a.NextRun, "runs": runs}
}

func (s *Server) listAutomations(w http.ResponseWriter, r *http.Request) {
	out := []map[string]any{}
	for _, a := range s.st.Automations() {
		out = append(out, s.automationView(a))
	}
	writeJSON(w, 200, out)
}

func (s *Server) getAutomation(w http.ResponseWriter, r *http.Request) {
	a, err := s.st.Automation(r.PathValue("id"))
	if err != nil {
		errCode(w, err)
		return
	}
	writeJSON(w, 200, s.automationView(a))
}

func (s *Server) createAutomation(w http.ResponseWriter, r *http.Request) {
	var in automationIn
	if err := decode(r, &in); err != nil {
		fail(w, 400, err.Error())
		return
	}
	if in.ProjectID == nil || in.Trigger == nil {
		fail(w, 400, "projectId and trigger are needed")
		return
	}
	a := &store.Automation{Enabled: true, Kind: "auto"}
	if code, msg := s.applyAutomation(a, in); code != 0 {
		fail(w, code, msg)
		return
	}
	if a.Name == "" {
		a.Name = describeTrigger(a.Trigger)
	}
	a, err := s.st.CreateAutomation(a)
	if err != nil {
		errCode(w, err)
		return
	}
	writeJSON(w, 201, s.automationView(a))
}

func (s *Server) patchAutomation(w http.ResponseWriter, r *http.Request) {
	var in automationIn
	if err := decode(r, &in); err != nil {
		fail(w, 400, err.Error())
		return
	}
	var code int
	var msg string
	a, err := s.st.UpdateAutomation(r.PathValue("id"), func(a *store.Automation) error {
		code, msg = s.applyAutomation(a, in)
		if code != 0 {
			return errBadInput
		}
		return nil
	})
	if code != 0 {
		fail(w, code, msg)
		return
	}
	if err != nil {
		errCode(w, err)
		return
	}
	writeJSON(w, 200, s.automationView(a))
}

func (s *Server) deleteAutomation(w http.ResponseWriter, r *http.Request) {
	if err := s.st.DeleteAutomation(r.PathValue("id")); err != nil {
		errCode(w, err)
		return
	}
	w.WriteHeader(204)
}

func (s *Server) runAutomation(w http.ResponseWriter, r *http.Request) {
	a, err := s.run.RunAutomation(r.PathValue("id"), "run now")
	if err != nil {
		errCode(w, err)
		return
	}
	writeJSON(w, 200, s.automationView(a))
}

var errBadInput = errors.New("bad input")

func itoa(n int) string { return strconv.Itoa(n) }

var weekdays = []string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}

func describeTrigger(t store.Trigger) string {
	switch t.Type {
	case "daily":
		return "Every day at " + t.At
	case "weekly":
		return "Every " + weekdays[t.Weekday] + " at " + t.At
	case "hours":
		if t.Hours == 1 {
			return "Every hour"
		}
		return "Every " + itoa(t.Hours) + " hours"
	case "folder":
		return "New files in " + t.Folder
	}
	return "Run by hand"
}

// keyGuide is the step-by-step guide to every key, with where this server stands on each.
func (s *Server) keyGuide(w http.ResponseWriter, r *http.Request) {
	st := s.run.Settings()
	ig := s.st.Integrations()
	set := map[string]bool{
		"none":           true,
		"anthropic":      st.AnthropicAPIKey != "",
		"claude-code":    st.Backend == "claude-cli",
		"kokoro":         s.run.KokoroReady(),
		"elevenlabs":     st.ElevenLabsAPIKey != "",
		"admin-token":    s.token != "",
		"public-address": st.PublicURL != "",
		"meta":           ig.Apps.MetaAppID != "",
		"google":         ig.Apps.GoogleClientID != "",
		"tiktok":         ig.Apps.TikTokClientKey != "",
		"api-key":        len(ig.APIKeys) > 0,
		"github":         false,
	}
	out := []map[string]any{}
	for _, k := range guide.Keys {
		out = append(out, map[string]any{"key": k, "done": set[k.ID]})
	}
	writeJSON(w, 200, out)
}
