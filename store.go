package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Snapshot is one saved look at a website on one date: what the site
// was, and what had changed since the last look. It is not a copy of
// the site itself - this program never downloads or crawls a website.
// The Wayback Machine link is only a link out to the real public
// archive, so you can check there what the site really looked like.
type Snapshot struct {
	ID      string `json:"id"`
	URL     string `json:"url"`
	Title   string `json:"title"`
	Date    string `json:"date"` // YYYY-MM-DD, the date this snapshot is about
	Notes   string `json:"notes"`
	Changed string `json:"changed"`
	Created string `json:"created"` // when the snapshot was saved here
}

var (
	errSnapshotNotFound = errors.New("snapshot not found")
	errBadURL           = errors.New("url must start with http:// or https://")
	errBadDate          = errors.New("date must be a real date like 2025-06-01")
	errFutureDate       = errors.New("date cannot be in the future")
	errTitleRequired    = errors.New("title is required")
)

// Store keeps snapshots in a JSON file, so they are still there after
// a restart. Writes go to a temporary file first, then the file is
// renamed over the old one, so a crash cannot leave half a file.
type Store struct {
	mu        sync.Mutex
	path      string
	snapshots []Snapshot
	next      int
}

func newStore(path string) (*Store, error) {
	s := &Store{path: path, next: 1}
	if data, err := os.ReadFile(path); err == nil {
		var saved []Snapshot
		if err := json.Unmarshal(data, &saved); err != nil {
			return nil, fmt.Errorf("cannot read saved snapshots: %w", err)
		}
		s.snapshots = saved
		for _, snap := range saved {
			var n int
			if _, err := fmt.Sscanf(snap.ID, "SNAP-%d", &n); err == nil && n >= s.next {
				s.next = n + 1
			}
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	if len(s.snapshots) == 0 {
		s.seed()
		if err := s.saveLocked(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *Store) seed() {
	now := time.Now().Format(time.RFC3339)
	s.snapshots = []Snapshot{
		{ID: "SNAP-001", URL: "https://hannashiferaw.com", Title: "Hanna Shiferaw — home page", Date: "2024-03-01", Notes: "First version I remember: a short intro and links to my projects.", Changed: "New home page, first version.", Created: now},
		{ID: "SNAP-002", URL: "https://hannashiferaw.com", Title: "Hanna Shiferaw — home page", Date: "2025-06-15", Notes: "Added the projects list and a contact link.", Changed: "Projects list added, contact link added.", Created: now},
		{ID: "SNAP-003", URL: "https://github.com", Title: "GitHub — home page", Date: "2023-01-10", Notes: "The dark home page with the big headline about building software.", Changed: "Home page design I saw when I first made my account.", Created: now},
		{ID: "SNAP-004", URL: "https://www.cbe.com.et", Title: "Commercial Bank of Ethiopia — home page", Date: "2025-11-30", Notes: "News and services on the front page, before the document signature work started.", Changed: "Services list updated.", Created: now},
	}
	s.next = 5
}

func (s *Store) saveLocked() error {
	data, err := json.MarshalIndent(s.snapshots, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0755); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func validateSnapshot(snap Snapshot) error {
	u, err := url.Parse(strings.TrimSpace(snap.URL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errBadURL
	}
	if strings.TrimSpace(snap.Title) == "" {
		return errTitleRequired
	}
	d, err := time.Parse("2006-01-02", strings.TrimSpace(snap.Date))
	if err != nil {
		return errBadDate
	}
	if d.After(time.Now()) {
		return errFutureDate
	}
	return nil
}

// Add saves a new snapshot, giving it the next SNAP number.
func (s *Store) Add(snap Snapshot) (Snapshot, error) {
	if err := validateSnapshot(snap); err != nil {
		return Snapshot{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	snap.ID = fmt.Sprintf("SNAP-%03d", s.next)
	s.next++
	snap.URL = strings.TrimSpace(snap.URL)
	snap.Title = strings.TrimSpace(snap.Title)
	snap.Date = strings.TrimSpace(snap.Date)
	snap.Created = time.Now().Format(time.RFC3339)
	s.snapshots = append(s.snapshots, snap)
	if err := s.saveLocked(); err != nil {
		return Snapshot{}, err
	}
	return snap, nil
}

// List returns all snapshots, newest date first. A search word filters
// by URL, title or notes.
func (s *Store) List(search string) []Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	q := strings.ToLower(strings.TrimSpace(search))
	out := make([]Snapshot, 0, len(s.snapshots))
	for _, snap := range s.snapshots {
		if q == "" || strings.Contains(strings.ToLower(snap.URL+" "+snap.Title+" "+snap.Notes), q) {
			out = append(out, snap)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Date == out[j].Date {
			return out[i].ID > out[j].ID
		}
		return out[i].Date > out[j].Date
	})
	return out
}

// Get returns one snapshot by its ID, or an error when there is none.
func (s *Store) Get(id string) (Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, snap := range s.snapshots {
		if snap.ID == id {
			return snap, nil
		}
	}
	return Snapshot{}, errSnapshotNotFound
}

// Delete removes one snapshot by its ID.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, snap := range s.snapshots {
		if snap.ID == id {
			s.snapshots = append(s.snapshots[:i], s.snapshots[i+1:]...)
			return s.saveLocked()
		}
	}
	return errSnapshotNotFound
}

// Timeline groups snapshots by year, newest year first, so you can
// see how a site changed over time.
func (s *Store) Timeline() map[string][]Snapshot {
	list := s.List("")
	groups := make(map[string][]Snapshot)
	for _, snap := range list {
		year := snap.Date[:4]
		groups[year] = append(groups[year], snap)
	}
	return groups
}

func dataFilePath() string {
	if p := os.Getenv("SNAPSHOTS_FILE"); p != "" {
		return p
	}
	return "snapshots.json"
}
