package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	s, err := newStore(filepath.Join(dir, "snapshots.json"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSeedsLoad(t *testing.T) {
	s := testStore(t)
	list := s.List("")
	if len(list) != 4 {
		t.Fatalf("want 4 seed snapshots, got %d", len(list))
	}
	if list[0].Date < list[1].Date {
		t.Fatalf("list should be newest date first, got %s then %s", list[0].Date, list[1].Date)
	}
}

func TestAddAndGet(t *testing.T) {
	s := testStore(t)
	saved, err := s.Add(Snapshot{URL: "https://example.com", Title: "Example", Date: "2025-01-02", Notes: "plain page", Changed: "nothing yet"})
	if err != nil {
		t.Fatal(err)
	}
	if saved.ID != "SNAP-005" {
		t.Fatalf("want SNAP-005, got %s", saved.ID)
	}
	got, err := s.Get("SNAP-005")
	if err != nil || got.Title != "Example" {
		t.Fatalf("get failed: %v %+v", err, got)
	}
}

func TestAddValidation(t *testing.T) {
	s := testStore(t)
	cases := []Snapshot{
		{URL: "not-a-url", Title: "X", Date: "2025-01-02"},
		{URL: "https://example.com", Title: "", Date: "2025-01-02"},
		{URL: "https://example.com", Title: "X", Date: "2025-13-40"},
		{URL: "https://example.com", Title: "X", Date: "2999-01-01"},
	}
	for i, c := range cases {
		if _, err := s.Add(c); err == nil {
			t.Fatalf("case %d should have failed validation: %+v", i, c)
		}
	}
	if len(s.List("")) != 4 {
		t.Fatalf("failed adds must not save anything, got %d", len(s.List("")))
	}
}

func TestSearchAndDelete(t *testing.T) {
	s := testStore(t)
	found := s.List("github")
	if len(found) != 1 || !strings.Contains(found[0].URL, "github.com") {
		t.Fatalf("search github should find 1, got %+v", found)
	}
	if err := s.Delete("SNAP-003"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get("SNAP-003"); err == nil {
		t.Fatal("deleted snapshot should be gone")
	}
	if err := s.Delete("SNAP-999"); err == nil {
		t.Fatal("deleting a missing snapshot should fail")
	}
}

func TestTimelineGroupsByYear(t *testing.T) {
	s := testStore(t)
	groups := s.Timeline()
	if len(groups["2025"]) != 2 {
		t.Fatalf("want 2 snapshots in 2025, got %d", len(groups["2025"]))
	}
	if len(groups["2024"]) != 1 || len(groups["2023"]) != 1 {
		t.Fatalf("wrong grouping: %+v", groups)
	}
}

func TestPersistenceAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "snapshots.json")
	s1, err := newStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s1.Add(Snapshot{URL: "https://example.org", Title: "Example Org", Date: "2024-05-05"}); err != nil {
		t.Fatal(err)
	}
	s2, err := newStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(s2.List("")) != 5 {
		t.Fatalf("want 5 snapshots after reload, got %d", len(s2.List("")))
	}
	if _, err := s2.Get("SNAP-005"); err != nil {
		t.Fatalf("saved snapshot missing after reload: %v", err)
	}
}

func TestWaybackURL(t *testing.T) {
	link := WaybackURL("https://example.com", "2025-06-01")
	want := "https://web.archive.org/web/20250601000000/https://example.com"
	if link != want {
		t.Fatalf("want %s, got %s", want, link)
	}
	if WaybackURL("https://example.com", "not-a-date") != "" {
		t.Fatal("bad date should give no link")
	}
}

func TestAPI(t *testing.T) {
	dir := t.TempDir()
	_ = os.Setenv("SNAPSHOTS_FILE", filepath.Join(dir, "snapshots.json"))
	t.Cleanup(func() { _ = os.Unsetenv("SNAPSHOTS_FILE") })
	s, err := newStore(dataFilePath())
	if err != nil {
		t.Fatal(err)
	}
	srv := &server{store: s}
	ts := httptest.NewServer(srv.routes())
	defer ts.Close()

	if r, err := http.Get(ts.URL + "/health"); err != nil || r.StatusCode != 200 {
		t.Fatalf("health failed: %v %v", err, r)
	}
	// Create, with a bad URL first (400), then a good one (201).
	bad, _ := http.Post(ts.URL+"/api/snapshots", "application/json", strings.NewReader(`{"url":"nope","title":"X","date":"2025-01-02"}`))
	if bad.StatusCode != 400 {
		t.Fatalf("bad url should be 400, got %d", bad.StatusCode)
	}
	good, err := http.Post(ts.URL+"/api/snapshots", "application/json", strings.NewReader(`{"url":"https://example.com","title":"Example","date":"2025-01-02"}`))
	if err != nil || good.StatusCode != 201 {
		t.Fatalf("create failed: %v status %v", err, good)
	}
	var saved Snapshot
	if err := json.NewDecoder(good.Body).Decode(&saved); err != nil {
		t.Fatal(err)
	}
	// Wayback link for the new snapshot.
	wb, err := http.Get(ts.URL + "/api/snapshots/" + saved.ID + "/wayback")
	if err != nil || wb.StatusCode != 200 {
		t.Fatalf("wayback failed: %v", err)
	}
	var wbBody map[string]string
	_ = json.NewDecoder(wb.Body).Decode(&wbBody)
	if !strings.HasPrefix(wbBody["wayback_url"], "https://web.archive.org/web/20250102") {
		t.Fatalf("wrong wayback link: %v", wbBody)
	}
	// Timeline, search, missing snapshot 404, home page.
	if r, _ := http.Get(ts.URL + "/api/timeline"); r.StatusCode != 200 {
		t.Fatalf("timeline should be 200, got %d", r.StatusCode)
	}
	if r, _ := http.Get(ts.URL + "/api/snapshots?search=example"); r.StatusCode != 200 {
		t.Fatalf("search should be 200, got %d", r.StatusCode)
	}
	if r, _ := http.Get(ts.URL + "/api/snapshots/SNAP-999"); r.StatusCode != 404 {
		t.Fatalf("missing snapshot should be 404, got %d", r.StatusCode)
	}
	if r, _ := http.Get(ts.URL + "/"); r.StatusCode != 200 {
		t.Fatalf("home page should be 200, got %d", r.StatusCode)
	}
}
