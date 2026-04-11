package hdd

import "fmt"

// HDD is the interface that both ADB and local backends implement.
type HDD interface {
	// Database operations
	ReadFactoryDB() ([]byte, error)              // Read encrypted MusubiDevice.db
	ReadFactoryDBDecrypted() ([]byte, error)      // Read and decrypt to plain SQLite
	WriteFactoryDB(data []byte) error             // Write encrypted MusubiDevice.db
	WriteFactoryDBFromPlain(plain []byte) error   // Encrypt plain SQLite and write
	ReadUserDB() ([]byte, error)
	WriteUserDB(data []byte) error

	// File operations
	ReadFile(path string) ([]byte, error)
	WriteFile(path string, data []byte) error
	DeleteFile(path string) error
	ListDir(path string) ([]string, error)
	MkdirAll(path string) error
	FileExists(path string) bool

	// Paths
	SongDir() string
	UserDir() string
	KaraokeDir() string
	RecDir() string

	// Info
	Mode() string
	Target() string
}

// SongFilePath returns the relative path for a factory song file.
// Example: songNo 5342 -> "000000/00000/5000/005342.HMC"
func SongFilePath(songNo int) string {
	thousands := (songNo / 1000) * 1000
	return fmt.Sprintf("000000/00000/%d/%06d.HMC", thousands, songNo)
}

// UserFilePath returns the relative path for a user song file.
// Example: songNo 900001 -> "00000/0001/900001.mp4"
func UserFilePath(songNo int) string {
	thousands := ((songNo % 100000) / 1000)
	return fmt.Sprintf("00000/%04d/%d.mp4", thousands, songNo)
}
