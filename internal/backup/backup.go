package backup

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"musubi-matrix/internal/hdd"
)

// BackupInfo contains metadata about a backup operation.
type BackupInfo struct {
	Date      string `json:"date"`
	Mode      string `json:"mode"` // "full" or "db-only"
	Path      string `json:"path"`
	SongCount int    `json:"songCount"`
	UserCount int    `json:"userCount"`
	Size      int64  `json:"size"`
}

// CreateDBBackup copies the database files (MusubiDevice.db, userlist.db, PhoneList.db)
// to a timestamped directory under outputPath.
func CreateDBBackup(h hdd.HDD, outputPath string) (*BackupInfo, error) {
	timestamp := time.Now().Format("20060102-150405")
	backupDir := filepath.Join(outputPath, "musubi-backup-db-"+timestamp)
	if err := os.MkdirAll(backupDir, 0755); err != nil {
		return nil, fmt.Errorf("create backup dir: %w", err)
	}

	info := &BackupInfo{
		Date: timestamp,
		Mode: "db-only",
		Path: backupDir,
	}

	var totalSize int64

	// MusubiDevice.db (factory)
	factoryData, err := h.ReadFactoryDB()
	if err != nil {
		return nil, fmt.Errorf("read factory DB: %w", err)
	}
	dst := filepath.Join(backupDir, "MusubiDevice.db")
	if err := os.WriteFile(dst, factoryData, 0644); err != nil {
		return nil, fmt.Errorf("write factory DB backup: %w", err)
	}
	totalSize += int64(len(factoryData))

	// userlist.db
	userData, err := h.ReadUserDB()
	if err == nil {
		dst = filepath.Join(backupDir, "userlist.db")
		if err := os.WriteFile(dst, userData, 0644); err != nil {
			return nil, fmt.Errorf("write user DB backup: %w", err)
		}
		totalSize += int64(len(userData))
	}

	// PhoneList.db (optional)
	phonePath := filepath.Join(h.KaraokeDir(), "PhoneList.db")
	phoneData, err := h.ReadFile(phonePath)
	if err == nil {
		dst = filepath.Join(backupDir, "PhoneList.db")
		if err := os.WriteFile(dst, phoneData, 0644); err != nil {
			return nil, fmt.Errorf("write phone DB backup: %w", err)
		}
		totalSize += int64(len(phoneData))
	}

	info.Size = totalSize
	return info, nil
}

// CreateFullBackup creates a tar.gz archive of SONG/, KARAOKE/, USER/, and REC/ directories.
// This can be very large depending on the number of songs on the HDD.
func CreateFullBackup(h hdd.HDD, outputPath string) (*BackupInfo, error) {
	if h.Mode() != "local" {
		return nil, fmt.Errorf("full backup is only supported in local mode (too slow over ADB)")
	}

	timestamp := time.Now().Format("20060102-150405")
	archivePath := filepath.Join(outputPath, "musubi-backup-full-"+timestamp+".tar.gz")

	info := &BackupInfo{
		Date: timestamp,
		Mode: "full",
		Path: archivePath,
	}

	outFile, err := os.Create(archivePath)
	if err != nil {
		return nil, fmt.Errorf("create archive file: %w", err)
	}
	defer outFile.Close()

	gzWriter := gzip.NewWriter(outFile)
	defer gzWriter.Close()

	tarWriter := tar.NewWriter(gzWriter)
	defer tarWriter.Close()

	dirs := []string{h.SongDir(), h.KaraokeDir(), h.UserDir(), h.RecDir()}

	for _, dir := range dirs {
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			continue
		}
		err := filepath.Walk(dir, func(path string, fi os.FileInfo, err error) error {
			if err != nil {
				return err
			}

			// Create tar header relative to the HDD base.
			relPath, err := filepath.Rel(h.Target(), path)
			if err != nil {
				relPath = path
			}

			header, err := tar.FileInfoHeader(fi, "")
			if err != nil {
				return fmt.Errorf("file info header for %s: %w", path, err)
			}
			header.Name = relPath

			if err := tarWriter.WriteHeader(header); err != nil {
				return fmt.Errorf("write header for %s: %w", path, err)
			}

			if fi.IsDir() {
				return nil
			}

			f, err := os.Open(path)
			if err != nil {
				return fmt.Errorf("open %s: %w", path, err)
			}
			defer f.Close()

			if _, err := io.Copy(tarWriter, f); err != nil {
				return fmt.Errorf("copy %s: %w", path, err)
			}

			info.Size += fi.Size()
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("walk %s: %w", dir, err)
		}
	}

	return info, nil
}

// RestoreDBBackup restores database files from a backup directory to the HDD.
func RestoreDBBackup(h hdd.HDD, backupPath string) error {
	// Restore MusubiDevice.db
	factoryPath := filepath.Join(backupPath, "MusubiDevice.db")
	factoryData, err := os.ReadFile(factoryPath)
	if err != nil {
		return fmt.Errorf("read factory DB backup: %w", err)
	}
	if err := h.WriteFactoryDB(factoryData); err != nil {
		return fmt.Errorf("write factory DB: %w", err)
	}

	// Restore userlist.db (optional)
	userPath := filepath.Join(backupPath, "userlist.db")
	userData, err := os.ReadFile(userPath)
	if err == nil {
		if err := h.WriteUserDB(userData); err != nil {
			return fmt.Errorf("write user DB: %w", err)
		}
	}

	// Restore PhoneList.db (optional)
	phoneSrc := filepath.Join(backupPath, "PhoneList.db")
	phoneData, err := os.ReadFile(phoneSrc)
	if err == nil {
		phoneDst := filepath.Join(h.KaraokeDir(), "PhoneList.db")
		if err := h.WriteFile(phoneDst, phoneData); err != nil {
			return fmt.Errorf("write phone DB: %w", err)
		}
	}

	return nil
}
