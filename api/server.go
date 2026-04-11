package api

import (
	"encoding/json"
	"net/http"
	"strconv"

	"musubi-matrix/internal/hdd"
	"musubi-matrix/internal/songdb"
)

// Server is the HTTP API server for Musubi Matrix.
type Server struct {
	DB  *songdb.SongDB
	HDD hdd.HDD
}

// NewServer creates a new API server.
func NewServer(db *songdb.SongDB, h hdd.HDD) *Server {
	return &Server{DB: db, HDD: h}
}

// RegisterRoutes registers all API routes on the given mux.
func (s *Server) RegisterRoutes(mux *http.ServeMux) {
	// Factory songs
	mux.HandleFunc("GET /api/songs", s.handleListSongs)
	mux.HandleFunc("POST /api/songs", s.handleCreateSong)
	mux.HandleFunc("PUT /api/songs", s.handleUpdateSong)
	mux.HandleFunc("DELETE /api/songs", s.handleDeleteSong)

	// User songs
	mux.HandleFunc("GET /api/users", s.handleListUsers)
	mux.HandleFunc("POST /api/users", s.handleCreateUser)
	mux.HandleFunc("PUT /api/users", s.handleUpdateUser)
	mux.HandleFunc("DELETE /api/users", s.handleDeleteUser)

	// Duplicate check
	mux.HandleFunc("GET /api/songs/check-duplicate", s.handleCheckDuplicate)

	// Bulk import
	mux.HandleFunc("GET /api/import/scan", s.handleScanImport)
	mux.HandleFunc("POST /api/import", s.handleBulkImport)

	// Stats and management
	mux.HandleFunc("GET /api/stats", s.handleStats)
	mux.HandleFunc("POST /api/backup", s.handleBackup)
	mux.HandleFunc("GET /api/export", s.handleExport)
	mux.HandleFunc("POST /api/save", s.handleSave)
}

// jsonResponse writes a JSON response with the given status code.
func jsonResponse(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

// jsonError writes a JSON error response.
func jsonError(w http.ResponseWriter, status int, msg string) {
	jsonResponse(w, status, map[string]string{"error": msg})
}

// intParam reads an integer query parameter with a default value.
func intParam(r *http.Request, name string, defaultVal int) int {
	s := r.URL.Query().Get(name)
	if s == "" {
		return defaultVal
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return defaultVal
	}
	return v
}
