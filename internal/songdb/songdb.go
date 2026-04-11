package songdb

import (
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"musubi-matrix/internal/hdd"

	_ "modernc.org/sqlite"
)

// SongDB provides access to the factory and user song databases.
type SongDB struct {
	hdd           hdd.HDD
	plainPath     string // temp decrypted factory DB
	userPlainPath string // temp user DB (already plain)
	factoryDB     *sql.DB
	userDB        *sql.DB
	dirty         bool
	userDirty     bool
}

// Open pulls the databases from the HDD, decrypts the factory DB, and opens both.
func Open(h hdd.HDD) (*SongDB, error) {
	sdb := &SongDB{hdd: h}

	// --- Factory DB (encrypted → decrypted via the HDD backend) ---
	plainData, err := h.ReadFactoryDBDecrypted()
	if err != nil {
		return nil, fmt.Errorf("read/decrypt factory DB: %w", err)
	}

	plainFile, err := writeTempFile("musubi-factory-plain-*.db", plainData)
	if err != nil {
		return nil, fmt.Errorf("write plain temp: %w", err)
	}
	sdb.plainPath = plainFile

	sdb.factoryDB, err = sql.Open("sqlite", sdb.plainPath)
	if err != nil {
		os.Remove(sdb.plainPath)
		return nil, fmt.Errorf("open factory DB: %w", err)
	}

	// --- User DB (plain SQLite) ---
	userData, err := h.ReadUserDB()
	if err != nil {
		// User DB might not exist yet; that's OK.
		userData = nil
	}

	if userData != nil {
		userPath, err := writeTempFile("musubi-user-*.db", userData)
		if err != nil {
			sdb.factoryDB.Close()
			os.Remove(sdb.plainPath)
			return nil, fmt.Errorf("write user temp: %w", err)
		}
		sdb.userPlainPath = userPath

		sdb.userDB, err = sql.Open("sqlite", sdb.userPlainPath)
		if err != nil {
			sdb.factoryDB.Close()
			os.Remove(sdb.plainPath)
			os.Remove(sdb.userPlainPath)
			return nil, fmt.Errorf("open user DB: %w", err)
		}
	}

	return sdb, nil
}

// Close re-encrypts and pushes back any dirty databases, then cleans up temp files.
func (db *SongDB) Close() error {
	var firstErr error

	if db.dirty && db.factoryDB != nil {
		db.factoryDB.Close()
		db.factoryDB = nil

		plainData, err := os.ReadFile(db.plainPath)
		if err == nil {
			if err := db.hdd.WriteFactoryDBFromPlain(plainData); err != nil && firstErr == nil {
				firstErr = fmt.Errorf("push factory DB: %w", err)
			}
		} else if firstErr == nil {
			firstErr = fmt.Errorf("read plain DB: %w", err)
		}
	}

	if db.userDirty && db.userDB != nil {
		db.userDB.Close()
		db.userDB = nil

		data, err := os.ReadFile(db.userPlainPath)
		if err == nil {
			if err := db.hdd.WriteUserDB(data); err != nil && firstErr == nil {
				firstErr = fmt.Errorf("push user DB: %w", err)
			}
		} else if firstErr == nil {
			firstErr = fmt.Errorf("read user DB: %w", err)
		}
	}

	if db.factoryDB != nil {
		db.factoryDB.Close()
	}
	if db.userDB != nil {
		db.userDB.Close()
	}
	if db.plainPath != "" {
		os.Remove(db.plainPath)
	}
	if db.userPlainPath != "" {
		os.Remove(db.userPlainPath)
	}

	return firstErr
}

// ---------- Factory song operations ----------

// ListSongs queries factory songs. An empty query returns all songs.
func (db *SongDB) ListSongs(query string, limit, offset int) ([]Song, int, error) {
	var totalCount int
	var args []interface{}

	where := ""
	if query != "" {
		where = "WHERE Index_Title LIKE ? OR Index_Singer LIKE ? OR CAST(songNo AS TEXT) LIKE ?"
		q := "%" + query + "%"
		args = append(args, q, q, q)
	}

	countSQL := "SELECT COUNT(*) FROM HMC_SongData " + where
	if err := db.factoryDB.QueryRow(countSQL, args...).Scan(&totalCount); err != nil {
		return nil, 0, fmt.Errorf("count songs: %w", err)
	}

	selectSQL := "SELECT songNo, COALESCE(Index_Title,''), COALESCE(Index_Singer,''), " +
		"COALESCE(Index_Writer,''), COALESCE(Index_Composer,''), COALESCE(National_Code,''), " +
		"COALESCE(SongType,''), COALESCE(Genre_Code,''), COALESCE(Banjugi_Key,''), " +
		"COALESCE(Gender_Code,''), COALESCE(Gender_Change,''), COALESCE(Movie_Code,''), " +
		"COALESCE(Use_YN,'Y'), COALESCE(VCD_Melody_YN,''), COALESCE(VCD_Volume,''), " +
		"COALESCE(VCD_LR,''), COALESCE(Copyright_Code,''), COALESCE(Volume_Code,''), " +
		"COALESCE(Volume_Index,''), COALESCE(Title_Inisial,''), COALESCE(Singer_Inisial,''), " +
		"COALESCE(Title_Alphabet,''), COALESCE(Singer_Alphabet,''), COALESCE(Title_AlphaInisial,''), " +
		"COALESCE(Singer_AlphaInisial,''), COALESCE(Title_SortOrder,0), COALESCE(Singer_SortOrder,0), " +
		"COALESCE(Merge_Value,''), COALESCE(Device,''), COALESCE(Company_Code,''), " +
		"COALESCE(Regional_Code,''), COALESCE(Reserved1,''), COALESCE(Reserved2,''), " +
		"COALESCE(Change_Date,'0') FROM HMC_SongData " + where + " ORDER BY songNo LIMIT ? OFFSET ?"

	args = append(args, limit, offset)
	rows, err := db.factoryDB.Query(selectSQL, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("query songs: %w", err)
	}
	defer rows.Close()

	var songs []Song
	for rows.Next() {
		var s Song
		if err := rows.Scan(
			&s.SongNo, &s.IndexTitle, &s.IndexSinger, &s.IndexWriter, &s.IndexComposer,
			&s.NationalCode, &s.SongType, &s.GenreCode, &s.BanjugiKey, &s.GenderCode,
			&s.GenderChange, &s.MovieCode, &s.UseYN, &s.VCDMelodyYN, &s.VCDVolume,
			&s.VCDLR, &s.CopyrightCode, &s.VolumeCode, &s.VolumeIndex, &s.TitleInisial,
			&s.SingerInisial, &s.TitleAlphabet, &s.SingerAlphabet, &s.TitleAlphaInisial,
			&s.SingerAlphaInisial, &s.TitleSortOrder, &s.SingerSortOrder, &s.MergeValue,
			&s.Device, &s.CompanyCode, &s.RegionalCode, &s.Reserved1, &s.Reserved2,
			&s.ChangeDate,
		); err != nil {
			return nil, 0, fmt.Errorf("scan song: %w", err)
		}
		songs = append(songs, s)
	}
	return songs, totalCount, rows.Err()
}

// GetSong retrieves a single factory song by number.
func (db *SongDB) GetSong(songNo int) (*Song, error) {
	s := &Song{}
	err := db.factoryDB.QueryRow(
		"SELECT songNo, COALESCE(Index_Title,''), COALESCE(Index_Singer,''), "+
			"COALESCE(Index_Writer,''), COALESCE(Index_Composer,''), COALESCE(National_Code,''), "+
			"COALESCE(SongType,''), COALESCE(Genre_Code,''), COALESCE(Banjugi_Key,''), "+
			"COALESCE(Gender_Code,''), COALESCE(Gender_Change,''), COALESCE(Movie_Code,''), "+
			"COALESCE(Use_YN,'Y'), COALESCE(VCD_Melody_YN,''), COALESCE(VCD_Volume,''), "+
			"COALESCE(VCD_LR,''), COALESCE(Copyright_Code,''), COALESCE(Volume_Code,''), "+
			"COALESCE(Volume_Index,''), COALESCE(Title_Inisial,''), COALESCE(Singer_Inisial,''), "+
			"COALESCE(Title_Alphabet,''), COALESCE(Singer_Alphabet,''), COALESCE(Title_AlphaInisial,''), "+
			"COALESCE(Singer_AlphaInisial,''), COALESCE(Title_SortOrder,0), COALESCE(Singer_SortOrder,0), "+
			"COALESCE(Merge_Value,''), COALESCE(Device,''), COALESCE(Company_Code,''), "+
			"COALESCE(Regional_Code,''), COALESCE(Reserved1,''), COALESCE(Reserved2,''), "+
			"COALESCE(Change_Date,'0') FROM HMC_SongData WHERE songNo = ?", songNo,
	).Scan(
		&s.SongNo, &s.IndexTitle, &s.IndexSinger, &s.IndexWriter, &s.IndexComposer,
		&s.NationalCode, &s.SongType, &s.GenreCode, &s.BanjugiKey, &s.GenderCode,
		&s.GenderChange, &s.MovieCode, &s.UseYN, &s.VCDMelodyYN, &s.VCDVolume,
		&s.VCDLR, &s.CopyrightCode, &s.VolumeCode, &s.VolumeIndex, &s.TitleInisial,
		&s.SingerInisial, &s.TitleAlphabet, &s.SingerAlphabet, &s.TitleAlphaInisial,
		&s.SingerAlphaInisial, &s.TitleSortOrder, &s.SingerSortOrder, &s.MergeValue,
		&s.Device, &s.CompanyCode, &s.RegionalCode, &s.Reserved1, &s.Reserved2,
		&s.ChangeDate,
	)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("song %d not found", songNo)
	}
	if err != nil {
		return nil, fmt.Errorf("get song %d: %w", songNo, err)
	}
	return s, nil
}

// InsertSong adds a new factory song to the database.
func (db *SongDB) InsertSong(s *Song) error {
	_, err := db.factoryDB.Exec(
		"INSERT INTO HMC_SongData (songNo, Index_Title, Index_Singer, Index_Writer, Index_Composer, "+
			"National_Code, SongType, Genre_Code, Banjugi_Key, Gender_Code, Gender_Change, "+
			"Movie_Code, Use_YN, VCD_Melody_YN, VCD_Volume, VCD_LR, Copyright_Code, "+
			"Volume_Code, Volume_Index, Title_Inisial, Singer_Inisial, Title_Alphabet, "+
			"Singer_Alphabet, Title_AlphaInisial, Singer_AlphaInisial, Title_SortOrder, "+
			"Singer_SortOrder, Merge_Value, Device, Company_Code, Regional_Code, "+
			"Reserved1, Reserved2, Change_Date) VALUES ("+
			"?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		s.SongNo, s.IndexTitle, s.IndexSinger, s.IndexWriter, s.IndexComposer,
		s.NationalCode, s.SongType, s.GenreCode, s.BanjugiKey, s.GenderCode,
		s.GenderChange, s.MovieCode, s.UseYN, s.VCDMelodyYN, s.VCDVolume,
		s.VCDLR, s.CopyrightCode, s.VolumeCode, s.VolumeIndex, s.TitleInisial,
		s.SingerInisial, s.TitleAlphabet, s.SingerAlphabet, s.TitleAlphaInisial,
		s.SingerAlphaInisial, s.TitleSortOrder, s.SingerSortOrder, s.MergeValue,
		s.Device, s.CompanyCode, s.RegionalCode, s.Reserved1, s.Reserved2,
		s.ChangeDate,
	)
	if err != nil {
		return fmt.Errorf("insert song %d: %w", s.SongNo, err)
	}
	db.dirty = true
	return nil
}

// UpdateSong updates an existing factory song.
func (db *SongDB) UpdateSong(s *Song) error {
	_, err := db.factoryDB.Exec(
		"UPDATE HMC_SongData SET Index_Title=?, Index_Singer=?, Index_Writer=?, Index_Composer=?, "+
			"National_Code=?, SongType=?, Genre_Code=?, Banjugi_Key=?, Gender_Code=?, Gender_Change=?, "+
			"Movie_Code=?, Use_YN=?, VCD_Melody_YN=?, VCD_Volume=?, VCD_LR=?, Copyright_Code=?, "+
			"Volume_Code=?, Volume_Index=?, Title_Inisial=?, Singer_Inisial=?, Title_Alphabet=?, "+
			"Singer_Alphabet=?, Title_AlphaInisial=?, Singer_AlphaInisial=?, Title_SortOrder=?, "+
			"Singer_SortOrder=?, Merge_Value=?, Device=?, Company_Code=?, Regional_Code=?, "+
			"Reserved1=?, Reserved2=?, Change_Date=? WHERE songNo=?",
		s.IndexTitle, s.IndexSinger, s.IndexWriter, s.IndexComposer,
		s.NationalCode, s.SongType, s.GenreCode, s.BanjugiKey, s.GenderCode,
		s.GenderChange, s.MovieCode, s.UseYN, s.VCDMelodyYN, s.VCDVolume,
		s.VCDLR, s.CopyrightCode, s.VolumeCode, s.VolumeIndex, s.TitleInisial,
		s.SingerInisial, s.TitleAlphabet, s.SingerAlphabet, s.TitleAlphaInisial,
		s.SingerAlphaInisial, s.TitleSortOrder, s.SingerSortOrder, s.MergeValue,
		s.Device, s.CompanyCode, s.RegionalCode, s.Reserved1, s.Reserved2,
		s.ChangeDate, s.SongNo,
	)
	if err != nil {
		return fmt.Errorf("update song %d: %w", s.SongNo, err)
	}
	db.dirty = true
	return nil
}

// DeleteSong removes a factory song by number.
func (db *SongDB) DeleteSong(songNo int) error {
	_, err := db.factoryDB.Exec("DELETE FROM HMC_SongData WHERE songNo = ?", songNo)
	if err != nil {
		return fmt.Errorf("delete song %d: %w", songNo, err)
	}
	db.dirty = true
	return nil
}

// NextSongNo returns the next available factory song number.
func (db *SongDB) NextSongNo() (int, error) {
	var maxNo int
	err := db.factoryDB.QueryRow("SELECT COALESCE(MAX(songNo), 0) FROM HMC_SongData").Scan(&maxNo)
	if err != nil {
		return 0, fmt.Errorf("next song no: %w", err)
	}
	return maxNo + 1, nil
}

// Count returns the total number of factory songs.
func (db *SongDB) Count() (int, error) {
	var count int
	err := db.factoryDB.QueryRow("SELECT COUNT(*) FROM HMC_SongData").Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count songs: %w", err)
	}
	return count, nil
}

// FindDuplicate checks if a song with a similar title and artist already exists.
// Returns the song number and true if found.
func (db *SongDB) FindDuplicate(title, artist string) (int, bool) {
	if db.factoryDB == nil {
		return 0, false
	}
	title = strings.TrimSpace(title)
	artist = strings.TrimSpace(artist)
	if title == "" {
		return 0, false
	}
	var songNo int
	var err error
	if artist != "" {
		err = db.factoryDB.QueryRow(
			"SELECT songNo FROM HMC_SongData WHERE TRIM(Index_Title) LIKE ? AND TRIM(Index_Singer) LIKE ? LIMIT 1",
			"%"+title+"%", "%"+artist+"%",
		).Scan(&songNo)
	} else {
		err = db.factoryDB.QueryRow(
			"SELECT songNo FROM HMC_SongData WHERE TRIM(Index_Title) LIKE ? LIMIT 1",
			"%"+title+"%",
		).Scan(&songNo)
	}
	if err != nil {
		return 0, false
	}
	return songNo, true
}

// ---------- User song operations ----------

// ListUserSongs queries user songs. An empty query returns all.
func (db *SongDB) ListUserSongs(query string, limit, offset int) ([]UserSong, int, error) {
	if db.userDB == nil {
		return nil, 0, fmt.Errorf("user database not available")
	}

	var totalCount int
	var args []interface{}

	where := ""
	if query != "" {
		where = "WHERE Index_Title LIKE ? OR Index_Singer LIKE ? OR CAST(songNo AS TEXT) LIKE ?"
		q := "%" + query + "%"
		args = append(args, q, q, q)
	}

	countSQL := "SELECT COUNT(*) FROM HMC_UserData" + where
	if err := db.userDB.QueryRow(countSQL, args...).Scan(&totalCount); err != nil {
		return nil, 0, fmt.Errorf("count user songs: %w", err)
	}

	selectSQL := "SELECT songNo, Index_Title, Index_Singer, filePath, Use_YN, Change_Date, Register_Date " +
		"FROM HMC_UserData" + where + " ORDER BY songNo LIMIT ? OFFSET ?"
	args = append(args, limit, offset)

	rows, err := db.userDB.Query(selectSQL, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("query user songs: %w", err)
	}
	defer rows.Close()

	var songs []UserSong
	for rows.Next() {
		var s UserSong
		if err := rows.Scan(&s.SongNo, &s.IndexTitle, &s.IndexSinger, &s.FilePath, &s.UseYN, &s.ChangeDate, &s.RegisterDate); err != nil {
			return nil, 0, fmt.Errorf("scan user song: %w", err)
		}
		songs = append(songs, s)
	}
	return songs, totalCount, rows.Err()
}

// GetUserSong retrieves a single user song by number.
func (db *SongDB) GetUserSong(songNo int) (*UserSong, error) {
	if db.userDB == nil {
		return nil, fmt.Errorf("user database not available")
	}
	s := &UserSong{}
	err := db.userDB.QueryRow(
		"SELECT songNo, Index_Title, Index_Singer, filePath, Use_YN, Change_Date, Register_Date FROM HMC_UserData WHERE songNo = ?",
		songNo,
	).Scan(&s.SongNo, &s.IndexTitle, &s.IndexSinger, &s.FilePath, &s.UseYN, &s.ChangeDate, &s.RegisterDate)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("user song %d not found", songNo)
	}
	if err != nil {
		return nil, fmt.Errorf("get user song %d: %w", songNo, err)
	}
	return s, nil
}

// InsertUserSong adds a new user song.
func (db *SongDB) InsertUserSong(s *UserSong) error {
	if db.userDB == nil {
		return fmt.Errorf("user database not available")
	}
	_, err := db.userDB.Exec(
		"INSERT INTO HMC_UserData (songNo, Index_Title, Index_Singer, filePath, Use_YN, Change_Date, Register_Date) VALUES (?, ?, ?, ?, ?, ?, ?)",
		s.SongNo, s.IndexTitle, s.IndexSinger, s.FilePath, s.UseYN, s.ChangeDate, s.RegisterDate,
	)
	if err != nil {
		return fmt.Errorf("insert user song %d: %w", s.SongNo, err)
	}
	db.userDirty = true
	return nil
}

// UpdateUserSong updates an existing user song.
func (db *SongDB) UpdateUserSong(s *UserSong) error {
	if db.userDB == nil {
		return fmt.Errorf("user database not available")
	}
	_, err := db.userDB.Exec(
		"UPDATE HMC_UserData SET Index_Title=?, Index_Singer=?, filePath=?, Use_YN=?, Change_Date=?, Register_Date=? WHERE songNo=?",
		s.IndexTitle, s.IndexSinger, s.FilePath, s.UseYN, s.ChangeDate, s.RegisterDate, s.SongNo,
	)
	if err != nil {
		return fmt.Errorf("update user song %d: %w", s.SongNo, err)
	}
	db.userDirty = true
	return nil
}

// DeleteUserSong removes a user song by number.
func (db *SongDB) DeleteUserSong(songNo int) error {
	if db.userDB == nil {
		return fmt.Errorf("user database not available")
	}
	_, err := db.userDB.Exec("DELETE FROM HMC_UserData WHERE songNo = ?", songNo)
	if err != nil {
		return fmt.Errorf("delete user song %d: %w", songNo, err)
	}
	db.userDirty = true
	return nil
}

// NextUserSongNo returns the next available user song number (starting at 900001).
func (db *SongDB) NextUserSongNo() (int, error) {
	if db.userDB == nil {
		return 900001, nil
	}
	var maxNo int
	err := db.userDB.QueryRow("SELECT COALESCE(MAX(songNo), 900000) FROM HMC_UserData").Scan(&maxNo)
	if err != nil {
		return 0, fmt.Errorf("next user song no: %w", err)
	}
	return maxNo + 1, nil
}

// UserCount returns the total number of user songs.
func (db *SongDB) UserCount() (int, error) {
	if db.userDB == nil {
		return 0, nil
	}
	var count int
	err := db.userDB.QueryRow("SELECT COUNT(*) FROM HMC_UserData").Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count user songs: %w", err)
	}
	return count, nil
}

// ListSongsByGenre queries factory songs filtered by genre code and optional search query.
func (db *SongDB) ListSongsByGenre(query, genre string, limit, offset int) ([]Song, int, error) {
	var totalCount int
	var args []interface{}

	where := "WHERE Genre_Code = ?"
	args = append(args, genre)
	if query != "" {
		where += " AND (Index_Title LIKE ? OR Index_Singer LIKE ? OR CAST(songNo AS TEXT) LIKE ?)"
		q := "%" + query + "%"
		args = append(args, q, q, q)
	}

	countSQL := "SELECT COUNT(*) FROM HMC_SongData " + where
	if err := db.factoryDB.QueryRow(countSQL, args...).Scan(&totalCount); err != nil {
		return nil, 0, fmt.Errorf("count songs by genre: %w", err)
	}

	selectSQL := "SELECT songNo, COALESCE(Index_Title,''), COALESCE(Index_Singer,''), " +
		"COALESCE(Index_Writer,''), COALESCE(Index_Composer,''), COALESCE(National_Code,''), " +
		"COALESCE(SongType,''), COALESCE(Genre_Code,''), COALESCE(Banjugi_Key,''), " +
		"COALESCE(Gender_Code,''), COALESCE(Gender_Change,''), COALESCE(Movie_Code,''), " +
		"COALESCE(Use_YN,'Y'), COALESCE(VCD_Melody_YN,''), COALESCE(VCD_Volume,''), " +
		"COALESCE(VCD_LR,''), COALESCE(Copyright_Code,''), COALESCE(Volume_Code,''), " +
		"COALESCE(Volume_Index,''), COALESCE(Title_Inisial,''), COALESCE(Singer_Inisial,''), " +
		"COALESCE(Title_Alphabet,''), COALESCE(Singer_Alphabet,''), COALESCE(Title_AlphaInisial,''), " +
		"COALESCE(Singer_AlphaInisial,''), COALESCE(Title_SortOrder,0), COALESCE(Singer_SortOrder,0), " +
		"COALESCE(Merge_Value,''), COALESCE(Device,''), COALESCE(Company_Code,''), " +
		"COALESCE(Regional_Code,''), COALESCE(Reserved1,''), COALESCE(Reserved2,''), " +
		"COALESCE(Change_Date,'0') FROM HMC_SongData " + where + " ORDER BY songNo LIMIT ? OFFSET ?"

	args = append(args, limit, offset)
	rows, err := db.factoryDB.Query(selectSQL, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("query songs by genre: %w", err)
	}
	defer rows.Close()

	var songs []Song
	for rows.Next() {
		var s Song
		if err := rows.Scan(
			&s.SongNo, &s.IndexTitle, &s.IndexSinger, &s.IndexWriter, &s.IndexComposer,
			&s.NationalCode, &s.SongType, &s.GenreCode, &s.BanjugiKey, &s.GenderCode,
			&s.GenderChange, &s.MovieCode, &s.UseYN, &s.VCDMelodyYN, &s.VCDVolume,
			&s.VCDLR, &s.CopyrightCode, &s.VolumeCode, &s.VolumeIndex, &s.TitleInisial,
			&s.SingerInisial, &s.TitleAlphabet, &s.SingerAlphabet, &s.TitleAlphaInisial,
			&s.SingerAlphaInisial, &s.TitleSortOrder, &s.SingerSortOrder, &s.MergeValue,
			&s.Device, &s.CompanyCode, &s.RegionalCode, &s.Reserved1, &s.Reserved2,
			&s.ChangeDate,
		); err != nil {
			return nil, 0, fmt.Errorf("scan song: %w", err)
		}
		songs = append(songs, s)
	}
	return songs, totalCount, rows.Err()
}

// Status returns a string describing the current database state.
func (db *SongDB) Status() string {
	status := "clean"
	if db.dirty || db.userDirty {
		status = "dirty"
	}
	return status
}

// Save flushes any dirty databases back to the HDD without closing the connection.
// After saving, the databases remain open for continued use.
func (db *SongDB) Save() error {
	if db.dirty && db.factoryDB != nil {
		plainData, err := os.ReadFile(db.plainPath)
		if err != nil {
			return fmt.Errorf("read plain DB for save: %w", err)
		}
		if err := db.hdd.WriteFactoryDBFromPlain(plainData); err != nil {
			return fmt.Errorf("push factory DB: %w", err)
		}
		db.dirty = false
	}

	if db.userDirty && db.userDB != nil {
		data, err := os.ReadFile(db.userPlainPath)
		if err != nil {
			return fmt.Errorf("read user DB: %w", err)
		}
		if err := db.hdd.WriteUserDB(data); err != nil {
			return fmt.Errorf("push user DB: %w", err)
		}
		db.userDirty = false
	}

	return nil
}

// ---------- Helpers ----------

func writeTempFile(pattern string, data []byte) (string, error) {
	f, err := os.CreateTemp("", pattern)
	if err != nil {
		return "", err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(f.Name())
		return "", err
	}
	f.Close()
	return f.Name(), nil
}

// decryptDB uses the sqlcipher CLI to decrypt an encrypted database to a plain SQLite file.
func decryptDB(encryptedPath, plainPath string) error {
	if err := checkSQLCipher(); err != nil {
		return err
	}
	key, err := hdd.DBKey()
	if err != nil {
		return err
	}
	pragma := fmt.Sprintf(
		"PRAGMA key='%s'; ATTACH DATABASE '%s' AS p KEY ''; SELECT sqlcipher_export('p'); DETACH DATABASE p;",
		key, plainPath,
	)
	cmd := exec.Command("sqlcipher", encryptedPath, pragma)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("sqlcipher decrypt: %w\n%s", err, out)
	}
	return nil
}

// encryptDB uses the sqlcipher CLI to encrypt a plain SQLite database.
func encryptDB(plainPath, encryptedPath string) error {
	if err := checkSQLCipher(); err != nil {
		return err
	}
	key, err := hdd.DBKey()
	if err != nil {
		return err
	}
	// Remove any existing output file first.
	os.Remove(encryptedPath)

	pragma := fmt.Sprintf(
		"ATTACH DATABASE '%s' AS e KEY '%s'; SELECT sqlcipher_export('e'); DETACH DATABASE e;",
		encryptedPath, key,
	)
	cmd := exec.Command("sqlcipher", plainPath, pragma)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("sqlcipher encrypt: %w\n%s", err, out)
	}
	return nil
}

// checkSQLCipher verifies that the sqlcipher CLI is available.
func checkSQLCipher() error {
	_, err := exec.LookPath("sqlcipher")
	if err != nil {
		return fmt.Errorf("sqlcipher CLI not found in PATH: install it with 'apt install sqlcipher' or 'brew install sqlcipher'")
	}
	return nil
}

