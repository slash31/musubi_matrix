package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"time"

	"musubi-matrix/internal/hdd"
	"musubi-matrix/internal/hmc"
	"musubi-matrix/internal/songdb"
)

// handleListSongs handles GET /api/songs
// Query params: q (search), genre, limit (default 50), offset (default 0), id (single song)
func (s *Server) handleListSongs(w http.ResponseWriter, r *http.Request) {
	// Single song lookup by id
	if idStr := r.URL.Query().Get("id"); idStr != "" {
		id := intParam(r, "id", 0)
		if id == 0 {
			jsonError(w, http.StatusBadRequest, "invalid id")
			return
		}
		song, err := s.DB.GetSong(id)
		if err != nil {
			jsonError(w, http.StatusNotFound, err.Error())
			return
		}
		jsonResponse(w, http.StatusOK, song)
		return
	}

	query := r.URL.Query().Get("q")
	genre := r.URL.Query().Get("genre")
	limit := intParam(r, "limit", 50)
	offset := intParam(r, "offset", 0)

	// If genre filter is set, use genre-aware query
	if genre != "" {
		songs, total, err := s.DB.ListSongsByGenre(query, genre, limit, offset)
		if err != nil {
			jsonError(w, http.StatusInternalServerError, err.Error())
			return
		}
		jsonResponse(w, http.StatusOK, map[string]interface{}{
			"songs": songs,
			"total": total,
		})
		return
	}

	songs, total, err := s.DB.ListSongs(query, limit, offset)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, map[string]interface{}{
		"songs": songs,
		"total": total,
	})
}

// handleCheckDuplicate handles GET /api/songs/check-duplicate?title=&artist=
func (s *Server) handleCheckDuplicate(w http.ResponseWriter, r *http.Request) {
	title := r.URL.Query().Get("title")
	artist := r.URL.Query().Get("artist")
	if title == "" {
		jsonResponse(w, http.StatusOK, map[string]interface{}{"duplicate": false})
		return
	}
	songNo, found := s.DB.FindDuplicate(title, artist)
	if !found {
		jsonResponse(w, http.StatusOK, map[string]interface{}{"duplicate": false})
		return
	}
	existing, err := s.DB.GetSong(songNo)
	if err != nil {
		jsonResponse(w, http.StatusOK, map[string]interface{}{"duplicate": false})
		return
	}
	jsonResponse(w, http.StatusOK, map[string]interface{}{
		"duplicate": true,
		"songNo":    songNo,
		"title":     existing.IndexTitle,
		"artist":    existing.IndexSinger,
	})
}

// handleCreateSong handles POST /api/songs
// Multipart form with mp3 file, optional cdg file, plus metadata fields.
// If replaceId is set, replaces the existing song instead of creating a new one.
func (s *Server) handleCreateSong(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(128 << 20); err != nil { // 128 MB max
		jsonError(w, http.StatusBadRequest, "invalid multipart form: "+err.Error())
		return
	}

	// Read MP3 file (required)
	mp3File, _, err := r.FormFile("mp3")
	if err != nil {
		jsonError(w, http.StatusBadRequest, "mp3 file required: "+err.Error())
		return
	}
	defer mp3File.Close()
	mp3Data, err := io.ReadAll(mp3File)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "read mp3: "+err.Error())
		return
	}

	// Read CDG file (optional)
	var cdgData []byte
	cdgFile, _, err := r.FormFile("cdg")
	if err == nil {
		defer cdgFile.Close()
		cdgData, err = io.ReadAll(cdgFile)
		if err != nil {
			jsonError(w, http.StatusInternalServerError, "read cdg: "+err.Error())
			return
		}
	}

	title := r.FormValue("title")
	artist := r.FormValue("artist")

	if title == "" {
		jsonError(w, http.StatusBadRequest, "title is required")
		return
	}

	// Check if this is a replace operation
	replaceId := intParam(r, "replaceId", 0)
	var songNo int
	var isReplace bool

	if replaceId > 0 {
		// Verify the existing song exists
		_, err := s.DB.GetSong(replaceId)
		if err != nil {
			jsonError(w, http.StatusNotFound, "song to replace not found")
			return
		}
		songNo = replaceId
		isReplace = true

		// Delete old HMC file
		oldHmcPath := filepath.Join(s.HDD.SongDir(), hdd.SongFilePath(songNo))
		_ = s.HDD.DeleteFile(oldHmcPath)
	} else {
		songNo, err = s.DB.NextSongNo()
		if err != nil {
			jsonError(w, http.StatusInternalServerError, "next song number: "+err.Error())
			return
		}
	}

	// Create HMC file
	hmcData, err := hmc.Create(songNo, title, artist, mp3Data, cdgData)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "create HMC: "+err.Error())
		return
	}

	// Write HMC to HDD
	hmcPath := filepath.Join(s.HDD.SongDir(), hdd.SongFilePath(songNo))
	hmcDir := filepath.Dir(hmcPath)
	if err := s.HDD.MkdirAll(hmcDir); err != nil {
		jsonError(w, http.StatusInternalServerError, "create song dir: "+err.Error())
		return
	}
	if err := s.HDD.WriteFile(hmcPath, hmcData); err != nil {
		jsonError(w, http.StatusInternalServerError, "write HMC: "+err.Error())
		return
	}

	// Build song record with factory defaults
	lang := r.FormValue("language")
	if lang == "" {
		lang = "0012"
	}
	songType := r.FormValue("songType")
	if songType == "" {
		songType = "0012"
	}
	song := &songdb.Song{
		SongNo:        songNo,
		IndexTitle:    title,
		IndexSinger:   artist,
		NationalCode:  lang,
		SongType:      songType,
		GenreCode:     r.FormValue("genre"),
		UseYN:         "Y",
		CopyrightCode: "7e1204b35dae07ec",
		VolumeCode:    "20161201",
		Device:        "0001",
		ChangeDate:    time.Now().Format("20060102"),
	}
	song.GenerateInitials()

	if isReplace {
		if err := s.DB.UpdateSong(song); err != nil {
			jsonError(w, http.StatusInternalServerError, "update song: "+err.Error())
			return
		}
	} else {
		if err := s.DB.InsertSong(song); err != nil {
			jsonError(w, http.StatusInternalServerError, "insert song: "+err.Error())
			return
		}
	}

	jsonResponse(w, http.StatusCreated, song)
}

// handleUpdateSong handles PUT /api/songs
// JSON body with songNo + fields to update.
func (s *Server) handleUpdateSong(w http.ResponseWriter, r *http.Request) {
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

	existing, err := s.DB.GetSong(songNo)
	if err != nil {
		jsonError(w, http.StatusNotFound, err.Error())
		return
	}

	// Apply updates to existing song
	applyUpdates(existing, updates)
	existing.GenerateInitials()
	existing.ChangeDate = time.Now().Format("20060102")

	if err := s.DB.UpdateSong(existing); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}

	jsonResponse(w, http.StatusOK, existing)
}

// handleDeleteSong handles DELETE /api/songs?id=
func (s *Server) handleDeleteSong(w http.ResponseWriter, r *http.Request) {
	songNo := intParam(r, "id", 0)
	if songNo == 0 {
		jsonError(w, http.StatusBadRequest, "id is required")
		return
	}

	// Delete HMC file from HDD
	hmcPath := filepath.Join(s.HDD.SongDir(), hdd.SongFilePath(songNo))
	_ = s.HDD.DeleteFile(hmcPath) // best effort

	if err := s.DB.DeleteSong(songNo); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}

	jsonResponse(w, http.StatusOK, map[string]string{
		"status": "deleted",
		"songNo": fmt.Sprintf("%d", songNo),
	})
}

// applyUpdates applies a map of field updates to an existing Song struct.
// Only fields shown in the editor are accepted.
func applyUpdates(s *songdb.Song, updates map[string]interface{}) {
	if v, ok := updates["title"].(string); ok {
		s.IndexTitle = v
	}
	if v, ok := updates["artist"].(string); ok {
		s.IndexSinger = v
	}
	if v, ok := updates["language"].(string); ok {
		s.NationalCode = v
	}
	if v, ok := updates["genre"].(string); ok {
		s.GenreCode = v
	}
	if v, ok := updates["useYN"].(string); ok {
		s.UseYN = v
	}
	if v, ok := updates["copyrightCode"].(string); ok {
		s.CopyrightCode = v
	}
	if v, ok := updates["volumeCode"].(string); ok {
		s.VolumeCode = v
	}
	if v, ok := updates["device"].(string); ok {
		s.Device = v
	}
}
