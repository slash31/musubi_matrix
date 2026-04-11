package api

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"musubi-matrix/internal/backup"
	"musubi-matrix/internal/songdb"
)

// handleBackup handles POST /api/backup
// JSON body: {"mode": "db" | "full"}
func (s *Server) handleBackup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Mode string `json:"mode"`
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}

	outputPath := req.Path
	if outputPath == "" {
		outputPath = "."
	}

	var info *backup.BackupInfo
	var err error

	switch req.Mode {
	case "full":
		info, err = backup.CreateFullBackup(s.HDD, outputPath)
	case "db", "":
		info, err = backup.CreateDBBackup(s.HDD, outputPath)
	default:
		jsonError(w, http.StatusBadRequest, "mode must be 'db' or 'full'")
		return
	}

	if err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// Fill in counts
	songCount, _ := s.DB.Count()
	userCount, _ := s.DB.UserCount()
	info.SongCount = songCount
	info.UserCount = userCount

	jsonResponse(w, http.StatusOK, info)
}

// handleExport handles GET /api/export?format=csv|json|txt
func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	format := r.URL.Query().Get("format")
	if format == "" {
		format = "json"
	}

	// Fetch all songs (large limit)
	songs, _, err := s.DB.ListSongs("", 100000, 0)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}

	switch format {
	case "json":
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", "attachment; filename=songlist.json")
		type exportSong struct {
			SongNo       int    `json:"songNo"`
			Title        string `json:"title"`
			Artist       string `json:"artist"`
			Genre        string `json:"genre"`
			Language     string `json:"language"`
			LanguageName string `json:"languageName"`
		}
		out := make([]exportSong, len(songs))
		for i, s := range songs {
			out[i] = exportSong{
				SongNo:       s.SongNo,
				Title:        s.IndexTitle,
				Artist:       s.IndexSinger,
				Genre:        s.GenreCode,
				Language:     s.NationalCode,
				LanguageName: songdb.LanguageName(s.NationalCode),
			}
		}
		json.NewEncoder(w).Encode(out)

	case "csv":
		w.Header().Set("Content-Type", "text/csv")
		w.Header().Set("Content-Disposition", "attachment; filename=songlist.csv")
		cw := csv.NewWriter(w)
		cw.Write([]string{"SongNo", "Title", "Artist", "Genre", "Language"})
		for _, s := range songs {
			cw.Write([]string{
				fmt.Sprintf("%d", s.SongNo),
				s.IndexTitle,
				s.IndexSinger,
				s.GenreCode,
				songdb.LanguageName(s.NationalCode),
			})
		}
		cw.Flush()

	case "txt":
		w.Header().Set("Content-Type", "text/plain")
		w.Header().Set("Content-Disposition", "attachment; filename=songlist.txt")
		var sb strings.Builder
		sb.WriteString("SongNo|Title|Artist|Genre|Language\n")
		for _, s := range songs {
			sb.WriteString(fmt.Sprintf("%d|%s|%s|%s|%s\n",
				s.SongNo, s.IndexTitle, s.IndexSinger, s.GenreCode, songdb.LanguageName(s.NationalCode)))
		}
		w.Write([]byte(sb.String()))

	default:
		jsonError(w, http.StatusBadRequest, "format must be csv, json, or txt")
	}
}
