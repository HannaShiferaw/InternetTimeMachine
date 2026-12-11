package main

import (
	_ "embed"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
)

//go:embed index.html
var indexHTML []byte

type server struct {
	store *Store
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	if r.Header.Get("Content-Type") != "" && !strings.Contains(r.Header.Get("Content-Type"), "application/json") {
		writeError(w, http.StatusBadRequest, "send JSON")
		return false
	}
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return false
	}
	return true
}

func (s *server) handleSnapshots(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, s.store.List(r.URL.Query().Get("search")))
	case http.MethodPost:
		var snap Snapshot
		if !decodeBody(w, r, &snap) {
			return
		}
		saved, err := s.store.Add(snap)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, saved)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *server) handleSnapshot(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, "snapshot id is required")
		return
	}
	switch r.Method {
	case http.MethodGet:
		snap, err := s.store.Get(id)
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, snap)
	case http.MethodDelete:
		if err := s.store.Delete(id); err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *server) handleWayback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	snap, err := s.store.Get(strings.TrimSpace(r.PathValue("id")))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	link := WaybackURL(snap.URL, snap.Date)
	if link == "" {
		writeError(w, http.StatusBadRequest, "bad date")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": snap.ID, "url": snap.URL, "date": snap.Date, "wayback_url": link})
}

func (s *server) handleTimeline(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	groups := s.store.Timeline()
	years := make([]string, 0, len(groups))
	for y := range groups {
		years = append(years, y)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(years)))
	type yearGroup struct {
		Year      string     `json:"year"`
		Snapshots []Snapshot `json:"snapshots"`
	}
	out := make([]yearGroup, 0, len(years))
	for _, y := range years {
		out = append(out, yearGroup{Year: y, Snapshots: groups[y]})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("/api/snapshots", s.handleSnapshots)
	mux.HandleFunc("/api/snapshots/{id}", s.handleSnapshot)
	mux.HandleFunc("/api/snapshots/{id}/wayback", s.handleWayback)
	mux.HandleFunc("/api/timeline", s.handleTimeline)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(indexHTML)
	})
	return mux
}

func main() {
	store, err := newStore(dataFilePath())
	if err != nil {
		log.Fatal("cannot open snapshots: ", err)
	}
	srv := &server{store: store}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Printf("internet time machine started on http://localhost:%s", port)
	log.Fatal(http.ListenAndServe(":"+port, srv.routes()))
}
