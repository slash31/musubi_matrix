package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"time"

	"musubi-matrix/internal/hdd"
	"musubi-matrix/internal/songdb"
)

// handleListUsers handles GET /api/users
// Query params: q (search), limit (default 50), offset (default 0)
func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query().Get("q")
	limit := intParam(r, "limit", 50)
	offset := intParam(r, "offset", 0)

	songs, total, err := s.DB.ListUserSongs(query, limit, offset)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, map[string]interface{}{
		"songs": songs,
		"total": total,
	})
}

// handleCreateUser handles POST /api/users
// Multipart form with mp4 or mp3 file + title + artist.
func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(256 << 20); err != nil { // 256 MB max
		jsonError(w, http.StatusBadRequest, "invalid multipart form: "+err.Error())
		return
	}

	// Read media file (required) — try "file" field
	mediaFile, header, err := r.FormFile("file")
	if err != nil {
		jsonError(w, http.StatusBadRequest, "file is required: "+err.Error())
		return
	}
	defer mediaFile.Close()

	mediaData, err := io.ReadAll(mediaFile)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "read file: "+err.Error())
		return
	}

	title := r.FormValue("title")
	artist := r.FormValue("artist")

	if title == "" {
		jsonError(w, http.StatusBadRequest, "title is required")
		return
	}

	// Get next user song number
	songNo, err := s.DB.NextUserSongNo()
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "next user song number: "+err.Error())
		return
	}

	// Determine file extension from upload
	ext := filepath.Ext(header.Filename)
	if ext == "" {
		ext = ".mp4"
	}

	// Write media file to HDD
	relPath := hdd.UserFilePath(songNo)
	// Replace .mp4 extension if the upload is .mp3
	if ext == ".mp3" {
		relPath = relPath[:len(relPath)-4] + ".mp3"
	}
	fullPath := filepath.Join(s.HDD.UserDir(), relPath)
	mediaDir := filepath.Dir(fullPath)
	if err := s.HDD.MkdirAll(mediaDir); err != nil {
		jsonError(w, http.StatusInternalServerError, "create user dir: "+err.Error())
		return
	}
	if err := s.HDD.WriteFile(fullPath, mediaData); err != nil {
		jsonError(w, http.StatusInternalServerError, "write file: "+err.Error())
		return
	}

	now := time.Now().Format("20060102")
	song := &songdb.UserSong{
		SongNo:       songNo,
		IndexTitle:   title,
		IndexSinger:  artist,
		FilePath:     relPath,
		UseYN:        "Y",
		ChangeDate:   now,
		RegisterDate: now,
	}

	if err := s.DB.InsertUserSong(song); err != nil {
		jsonError(w, http.StatusInternalServerError, "insert user song: "+err.Error())
		return
	}

	jsonResponse(w, http.StatusCreated, song)
}

// handleUpdateUser handles PUT /api/users
// JSON body with songNo + title/artist to update.
func (s *Server) handleUpdateUser(w http.ResponseWriter, r *http.Request) {
	var updates map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&updates); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}

	songNoVal, ok := updates["songNo"]
	if !ok {
		jsonError(w, http.StatusBadRequest, "songNo is required")
		return
	}
	songNo := int(songNoVal.(float64))

	existing, err := s.DB.GetUserSong(songNo)
	if err != nil {
		jsonError(w, http.StatusNotFound, err.Error())
		return
	}

	if v, ok := updates["title"].(string); ok {
		existing.IndexTitle = v
	}
	if v, ok := updates["artist"].(string); ok {
		existing.IndexSinger = v
	}
	existing.ChangeDate = time.Now().Format("20060102")

	if err := s.DB.UpdateUserSong(existing); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}

	jsonResponse(w, http.StatusOK, existing)
}

// handleDeleteUser handles DELETE /api/users?id=
func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	songNo := intParam(r, "id", 0)
	if songNo == 0 {
		jsonError(w, http.StatusBadRequest, "id is required")
		return
	}

	// Try to get the user song to find its file path
	userSong, err := s.DB.GetUserSong(songNo)
	if err == nil && userSong.FilePath != "" {
		fullPath := filepath.Join(s.HDD.UserDir(), userSong.FilePath)
		_ = s.HDD.DeleteFile(fullPath) // best effort
	}

	if err := s.DB.DeleteUserSong(songNo); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}

	jsonResponse(w, http.StatusOK, map[string]string{
		"status": "deleted",
		"songNo": fmt.Sprintf("%d", songNo),
	})
}
