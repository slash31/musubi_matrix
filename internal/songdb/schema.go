package songdb

import (
	"strings"
	"unicode"
)

// Song represents a row in the SongList table of MusubiDevice.db.
type Song struct {
	SongNo             int    `json:"songNo" db:"songNo"`
	IndexTitle         string `json:"title" db:"Index_Title"`
	IndexSinger        string `json:"artist" db:"Index_Singer"`
	IndexWriter        string `json:"writer" db:"Index_Writer"`
	IndexComposer      string `json:"composer" db:"Index_Composer"`
	NationalCode       string `json:"language" db:"National_Code"`
	SongType           string `json:"songType" db:"SongType"`
	GenreCode          string `json:"genre" db:"Genre_Code"`
	BanjugiKey         string `json:"banjugiKey" db:"Banjugi_Key"`
	GenderCode         string `json:"genderCode" db:"Gender_Code"`
	GenderChange       string `json:"genderChange" db:"Gender_Change"`
	MovieCode          string `json:"movieCode" db:"Movie_Code"`
	UseYN              string `json:"useYN" db:"Use_YN"`
	VCDMelodyYN        string `json:"vcdMelodyYN" db:"VCD_Melody_YN"`
	VCDVolume          string `json:"vcdVolume" db:"VCD_Volume"`
	VCDLR              string `json:"vcdLR" db:"VCD_LR"`
	CopyrightCode      string `json:"copyrightCode" db:"Copyright_Code"`
	VolumeCode         string `json:"volumeCode" db:"Volume_Code"`
	VolumeIndex        string `json:"volumeIndex" db:"Volume_Index"`
	TitleInisial       string `json:"titleInitial" db:"Title_Inisial"`
	SingerInisial      string `json:"singerInitial" db:"Singer_Inisial"`
	TitleAlphabet      string `json:"titleAlphabet" db:"Title_Alphabet"`
	SingerAlphabet     string `json:"singerAlphabet" db:"Singer_Alphabet"`
	TitleAlphaInisial  string `json:"titleAlphaInitial" db:"Title_AlphaInisial"`
	SingerAlphaInisial string `json:"singerAlphaInitial" db:"Singer_AlphaInisial"`
	TitleSortOrder     int    `json:"titleSortOrder" db:"Title_SortOrder"`
	SingerSortOrder    int    `json:"singerSortOrder" db:"Singer_SortOrder"`
	MergeValue         string `json:"mergeValue" db:"Merge_Value"`
	Device             string `json:"device" db:"Device"`
	CompanyCode        string `json:"companyCode" db:"Company_Code"`
	RegionalCode       string `json:"regionalCode" db:"Regional_Code"`
	Reserved1          string `json:"reserved1" db:"Reserved1"`
	Reserved2          string `json:"reserved2" db:"Reserved2"`
	ChangeDate         string `json:"changeDate" db:"Change_Date"`
}

// UserSong represents a row in the userlist table of userlist.db.
type UserSong struct {
	SongNo       int    `json:"songNo" db:"songNo"`
	IndexTitle   string `json:"title" db:"Index_Title"`
	IndexSinger  string `json:"artist" db:"Index_Singer"`
	FilePath     string `json:"filePath" db:"filePath"`
	UseYN        string `json:"useYN" db:"Use_YN"`
	ChangeDate   string `json:"changeDate" db:"Change_Date"`
	RegisterDate string `json:"registerDate" db:"Register_Date"`
}

// NationalCodes maps language codes to human-readable language names.
var NationalCodes = map[string]string{
	"KOR": "Korean",
	"JPN": "Japanese",
	"CHN": "Chinese",
	"ENG": "English",
	"SPN": "Spanish",
	"VTN": "Vietnamese",
	"TGL": "Tagalog",
	"THA": "Thai",
	"IND": "Indonesian",
	"RUS": "Russian",
	"HIN": "Hindi",
	"ETC": "Other",
}

// LanguageNames maps numeric language codes (as stored in the DB) to human-readable names.
var LanguageNames = map[string]string{
	"0012": "English",
	"0000": "Korean",
	"0004": "Japanese",
	"0002": "Chinese",
	"0006": "Spanish",
	"0015": "Filipino",
	"0001": "Vietnamese",
	"0007": "Russian",
	"0008": "Indian",
	"0003": "Thai",
	"0009": "Indonesian",
	"0099": "Other",
}

// LanguageName returns the human-readable name for a numeric language code.
func LanguageName(code string) string {
	if name, ok := LanguageNames[code]; ok {
		return name
	}
	return code
}

// GenreCodes is a list of known genre codes used in the database.
var GenreCodes = []string{
	"POP",
	"ROCK",
	"BALLAD",
	"DANCE",
	"HIPHOP",
	"RNB",
	"TROT",
	"FOLK",
	"OST",
	"KIDS",
	"CLASSIC",
	"JAZZ",
	"ETC",
}

// GenerateInitials fills in the initial/alphabet fields from the title and artist.
func (s *Song) GenerateInitials() {
	s.TitleInisial = extractInitials(s.IndexTitle)
	s.SingerInisial = extractInitials(s.IndexSinger)
	s.TitleAlphabet = toAlphabet(s.IndexTitle)
	s.SingerAlphabet = toAlphabet(s.IndexSinger)
	s.TitleAlphaInisial = extractAlphaInitials(s.IndexTitle)
	s.SingerAlphaInisial = extractAlphaInitials(s.IndexSinger)
}

// extractInitials returns the first character of each word, uppercased.
func extractInitials(s string) string {
	words := strings.Fields(s)
	var initials []rune
	for _, w := range words {
		runes := []rune(w)
		if len(runes) > 0 {
			initials = append(initials, runes[0])
		}
	}
	return string(initials)
}

// toAlphabet converts a string to its ASCII-alphabet representation,
// stripping non-letter characters and uppercasing.
func toAlphabet(s string) string {
	var result []rune
	for _, r := range s {
		if unicode.IsLetter(r) && r < 128 {
			result = append(result, unicode.ToUpper(r))
		}
	}
	return string(result)
}

// extractAlphaInitials returns the first letter of each word, uppercased, ASCII only.
func extractAlphaInitials(s string) string {
	words := strings.Fields(s)
	var initials []rune
	for _, w := range words {
		for _, r := range w {
			if unicode.IsLetter(r) && r < 128 {
				initials = append(initials, unicode.ToUpper(r))
				break
			}
		}
	}
	return string(initials)
}
