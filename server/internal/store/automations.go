package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Automation makes a video about a product on its own: on a schedule, or when new files land
// in a folder on this machine. It lives in data/automations.json.
type Automation struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	ProjectID string         `json:"projectId"`
	Enabled   bool           `json:"enabled"`
	Trigger   Trigger        `json:"trigger"`
	Kind      string         `json:"kind"`
	Format    string         `json:"format,omitempty"`
	Style     map[string]any `json:"style,omitempty"`
	Brief     string         `json:"brief,omitempty"`
	Output    string         `json:"output,omitempty"`
	// AutoRender approves and renders the video when it passes the claim checks.
	AutoRender bool `json:"autoRender"`
	// Publish posts the rendered video to these accounts (needs AutoRender).
	Publish   []PublishRequest `json:"publish,omitempty"`
	CreatedAt time.Time        `json:"createdAt"`
	LastRun   *time.Time       `json:"lastRun,omitempty"`
	NextRun   *time.Time       `json:"nextRun,omitempty"`
	// Seen holds the folder's files (name to modification time) already used.
	Seen map[string]int64 `json:"seen,omitempty"`
	Runs []AutomationRun  `json:"runs"`
}

// Trigger types: daily (at At), weekly (on Weekday at At), hours (every Hours), folder (new files
// in Folder), manual (only Run now).
type Trigger struct {
	Type    string `json:"type"`
	At      string `json:"at,omitempty"`      // "09:00", local time
	Weekday int    `json:"weekday,omitempty"` // 0 Sunday ... 6 Saturday
	Hours   int    `json:"hours,omitempty"`
	Folder  string `json:"folder,omitempty"`
}

type AutomationRun struct {
	At      time.Time `json:"at"`
	VideoID string    `json:"videoId,omitempty"`
	Reason  string    `json:"reason"`
	Error   string    `json:"error,omitempty"`
}

const maxRuns = 30

func (s *Store) automationsPath() string { return filepath.Join(s.dir, "automations.json") }

func (s *Store) loadAutomations() ([]*Automation, error) {
	b, err := os.ReadFile(s.automationsPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var list []*Automation
	if err := json.Unmarshal(b, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (s *Store) saveAutomations(list []*Automation) error {
	return writeJSON(s.automationsPath(), list, 0o600)
}

// Automations lists them, oldest first.
func (s *Store) Automations() []*Automation {
	s.autoMu.Lock()
	defer s.autoMu.Unlock()
	list, _ := s.loadAutomations()
	sort.Slice(list, func(i, j int) bool { return list[i].CreatedAt.Before(list[j].CreatedAt) })
	return list
}

func (s *Store) Automation(id string) (*Automation, error) {
	for _, a := range s.Automations() {
		if a.ID == id {
			return a, nil
		}
	}
	return nil, ErrNotFound
}

func (s *Store) CreateAutomation(a *Automation) (*Automation, error) {
	s.autoMu.Lock()
	defer s.autoMu.Unlock()
	list, err := s.loadAutomations()
	if err != nil {
		return nil, err
	}
	a.ID = NewID("auto")
	a.CreatedAt = time.Now().UTC()
	if a.Runs == nil {
		a.Runs = []AutomationRun{}
	}
	list = append(list, a)
	return a, s.saveAutomations(list)
}

// UpdateAutomation changes one under the lock and saves it.
func (s *Store) UpdateAutomation(id string, fn func(a *Automation) error) (*Automation, error) {
	s.autoMu.Lock()
	defer s.autoMu.Unlock()
	list, err := s.loadAutomations()
	if err != nil {
		return nil, err
	}
	for _, a := range list {
		if a.ID != id {
			continue
		}
		if err := fn(a); err != nil {
			return nil, err
		}
		if len(a.Runs) > maxRuns {
			a.Runs = a.Runs[len(a.Runs)-maxRuns:]
		}
		return a, s.saveAutomations(list)
	}
	return nil, ErrNotFound
}

func (s *Store) DeleteAutomation(id string) error {
	s.autoMu.Lock()
	defer s.autoMu.Unlock()
	list, err := s.loadAutomations()
	if err != nil {
		return err
	}
	for i, a := range list {
		if a.ID == id {
			return s.saveAutomations(append(list[:i], list[i+1:]...))
		}
	}
	return ErrNotFound
}
