package api

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"musubi-matrix/internal/hdd"
	"musubi-matrix/internal/hmc"
	"musubi-matrix/internal/songdb"
)

// ImportResult tracks the result of a bulk import.
type ImportResult struct {
	Total    int      `json:"total"`
	Imported int      `json:"imported"`
	Skipped  int      `json:"skipped"`
	Errors   []string `json:"errors"`
}

// handleBulkImport scans a local directory for CDG+MP3 pairs and imports them.
// POST /api/import?path=/path/to/folder&genre=Pop&language=0012&songType=0012
// SongSettings holds per-song import settings from the UI.
type SongSettings struct {
	Name     string `json:"name"`
	SongType string `json:"songType"`
	Genre    string `json:"genre"`
	Language string `json:"language"`
}

func (s *Server) handleBulkImport(w http.ResponseWriter, r *http.Request) {
	dir := r.URL.Query().Get("path")
	if dir == "" {
		jsonError(w, http.StatusBadRequest, "path parameter required")
		return
	}

	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		jsonError(w, http.StatusBadRequest, "path is not a valid directory: "+dir)
		return
	}

	// Read per-song settings from JSON body
	var perSong []SongSettings
	if r.Body != nil {
		json.NewDecoder(r.Body).Decode(&perSong)
	}

	// Build a lookup map by song name
	settingsMap := map[string]SongSettings{}
	for _, ss := range perSong {
		settingsMap[ss.Name] = ss
	}

	// Scan for CDG+MP3 pairs
	pairs := findCDGPairs(dir)

	// If per-song settings were provided, only import those songs
	filterBySettings := len(settingsMap) > 0

	result := ImportResult{Total: len(pairs)}

	for _, pair := range pairs {
		ss, ok := settingsMap[pair.name]
		if filterBySettings && !ok {
			// This song wasn't selected — skip it
			continue
		}
		if !ok {
			ss = SongSettings{SongType: "0012", Genre: "", Language: "0012"}
		}
		if ss.SongType == "" {
			ss.SongType = "0012"
		}
		if ss.Language == "" {
			ss.Language = "0012"
		}

		err := s.importPair(pair, ss.Genre, ss.Language, ss.SongType)
		if err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("%s: %s", pair.name, err.Error()))
			result.Skipped++
			log.Printf("[import] ERROR %s: %v", pair.name, err)
		} else {
			result.Imported++
			log.Printf("[import] OK %s (song #%d)", pair.name, pair.songNo)
		}
	}

	jsonResponse(w, http.StatusOK, result)
}

// handleScanImport previews what would be imported without actually doing it.
// GET /api/import/scan?path=/path/to/folder
func (s *Server) handleScanImport(w http.ResponseWriter, r *http.Request) {
	dir := r.URL.Query().Get("path")
	if dir == "" {
		jsonError(w, http.StatusBadRequest, "path parameter required")
		return
	}

	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		jsonError(w, http.StatusBadRequest, "path is not a valid directory: "+dir)
		return
	}

	pairs := findCDGPairs(dir)

	type preview struct {
		Name      string `json:"name"`
		Title     string `json:"title"`
		Artist    string `json:"artist"`
		HasCDG    bool   `json:"hasCdg"`
		HasMP3    bool   `json:"hasMp3"`
		Duplicate bool   `json:"duplicate"`
		DupSongNo int    `json:"dupSongNo,omitempty"`
	}

	var items []preview
	for _, p := range pairs {
		item := preview{
			Name:   p.name,
			Title:  p.title,
			Artist: p.artist,
			HasCDG: p.cdgPath != "",
			HasMP3: p.mp3Path != "",
		}
		// Check for duplicates in the existing database
		if dupNo, found := s.DB.FindDuplicate(p.title, p.artist); found {
			item.Duplicate = true
			item.DupSongNo = dupNo
		}
		items = append(items, item)
	}

	jsonResponse(w, http.StatusOK, map[string]any{
		"path":  dir,
		"count": len(items),
		"songs": items,
	})
}

type cdgPair struct {
	name    string
	title   string
	artist  string
	mp3Path string
	cdgPath string
	songNo  int // filled during import
}

// findCDGPairs scans a directory tree for MP3 files with optional matching CDG files.
// Looks for patterns:
//   - folder/Title - Artist.mp3 + folder/Title - Artist.cdg
//   - folder/subfolder/song.mp3 + folder/subfolder/song.cdg
func findCDGPairs(dir string) []cdgPair {
	mp3s := map[string]string{} // base name (without ext) -> full path
	cdgs := map[string]string{} // base name (without ext) -> full path

	filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		key := filepath.Join(filepath.Dir(path), base) // unique key per location

		switch ext {
		case ".mp3":
			mp3s[key] = path
		case ".cdg":
			cdgs[key] = path
		}
		return nil
	})

	var pairs []cdgPair
	for key, mp3Path := range mp3s {
		base := filepath.Base(key)
		title, artist := parseFilename(base)

		p := cdgPair{
			name:    base,
			title:   title,
			artist:  artist,
			mp3Path: mp3Path,
			cdgPath: cdgs[key], // may be empty if no CDG
		}
		pairs = append(pairs, p)
	}

	return pairs
}

// parseFilename extracts title and artist from a filename.
// Supports: "Title - Artist", "Title-Artist", just "Title"
func parseFilename(name string) (title, artist string) {
	// Try " - " first (most common CDG naming)
	if idx := strings.Index(name, " - "); idx > 0 {
		return strings.TrimSpace(name[:idx]), strings.TrimSpace(name[idx+3:])
	}
	// Try single dash
	if idx := strings.Index(name, "-"); idx > 0 {
		return strings.TrimSpace(name[:idx]), strings.TrimSpace(name[idx+1:])
	}
	return strings.TrimSpace(name), ""
}

func (s *Server) importPair(pair cdgPair, genre, lang, songType string) error {
	mp3Data, err := os.ReadFile(pair.mp3Path)
	if err != nil {
		return fmt.Errorf("read mp3: %w", err)
	}

	var cdgData []byte
	if pair.cdgPath != "" {
		cdgData, err = os.ReadFile(pair.cdgPath)
		if err != nil {
			return fmt.Errorf("read cdg: %w", err)
		}
	}

	songNo, err := s.DB.NextSongNo()
	if err != nil {
		return fmt.Errorf("next song number: %w", err)
	}
	pair.songNo = songNo

	// Create HMC file
	hmcData, err := hmc.Create(songNo, pair.title, pair.artist, mp3Data, cdgData)
	if err != nil {
		return fmt.Errorf("create HMC: %w", err)
	}

	// Write HMC to drive
	hmcPath := filepath.Join(s.HDD.SongDir(), hdd.SongFilePath(songNo))
	hmcDir := filepath.Dir(hmcPath)
	if err := s.HDD.MkdirAll(hmcDir); err != nil {
		return fmt.Errorf("create dir: %w", err)
	}
	if err := s.HDD.WriteFile(hmcPath, hmcData); err != nil {
		return fmt.Errorf("write HMC: %w", err)
	}

	// Insert DB record
	song := &songdb.Song{
		SongNo:        songNo,
		IndexTitle:    pair.title,
		IndexSinger:   pair.artist,
		NationalCode:  lang,
		SongType:      songType,
		GenreCode:     genre,
		UseYN:         "Y",
		CopyrightCode: "7e1204b35dae07ec",
		VolumeCode:    "20161201",
		Device:        "0001",
		ChangeDate:    time.Now().Format("20060102"),
	}
	song.GenerateInitials()

	if err := s.DB.InsertSong(song); err != nil {
		return fmt.Errorf("insert DB: %w", err)
	}

	return nil
}
