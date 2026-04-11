package api

import (
	"net/http"
)

// handleStats handles GET /api/stats
func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	songCount, _ := s.DB.Count()
	userCount, _ := s.DB.UserCount()

	jsonResponse(w, http.StatusOK, map[string]interface{}{
		"mode":      s.HDD.Mode(),
		"target":    s.HDD.Target(),
		"songCount": songCount,
		"userCount": userCount,
		"dbStatus":  s.DB.Status(),
	})
}

// handleSave handles POST /api/save
// Flushes dirty databases back to the device/disk.
func (s *Server) handleSave(w http.ResponseWriter, r *http.Request) {
	if err := s.DB.Save(); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, map[string]string{
		"status": "saved",
	})
}
