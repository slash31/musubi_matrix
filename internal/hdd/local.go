package hdd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// LocalBackend implements HDD using standard filesystem operations on a mounted drive.
type LocalBackend struct {
	basePath string
}

// NewLocal creates a LocalBackend after verifying the mount path contains the expected directories.
func NewLocal(mountPath string) (*LocalBackend, error) {
	info, err := os.Stat(mountPath)
	if err != nil {
		return nil, fmt.Errorf("mount path %s: %w", mountPath, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("mount path %s is not a directory", mountPath)
	}

	required := []string{"KARAOKE", "SONG", "USER"}
	for _, dir := range required {
		p := filepath.Join(mountPath, dir)
		if _, err := os.Stat(p); err != nil {
			return nil, fmt.Errorf("required directory %s not found: %w", p, err)
		}
	}

	return &LocalBackend{basePath: mountPath}, nil
}

func (l *LocalBackend) ReadFactoryDB() ([]byte, error) {
	return os.ReadFile(filepath.Join(l.basePath, "KARAOKE", "MusubiDevice.db"))
}

func (l *LocalBackend) ReadFactoryDBDecrypted() ([]byte, error) {
	encPath := filepath.Join(l.basePath, "KARAOKE", "MusubiDevice.db")

	// Try to decrypt using the system sqlcipher CLI with v3 compatibility
	plainPath := filepath.Join(os.TempDir(), "musubi-matrix-plain.db")
	os.Remove(plainPath)

	key, err := DBKey()
	if err != nil {
		return nil, err
	}

	// SQLCipher 4.x with explicit v3 algorithm settings to read SQLCipher 3.x DBs
	query := fmt.Sprintf(
		"PRAGMA key='%s'; PRAGMA cipher_page_size = 1024; PRAGMA kdf_iter = 64000; PRAGMA cipher_hmac_algorithm = HMAC_SHA1; PRAGMA cipher_kdf_algorithm = PBKDF2_HMAC_SHA1; ATTACH DATABASE '%s' AS p KEY ''; SELECT sqlcipher_export('p'); DETACH DATABASE p;",
		key, plainPath,
	)

	cmd := exec.Command("sqlcipher", encPath, query)
	if out, err := cmd.CombinedOutput(); err != nil {
		os.Remove(plainPath)
		return nil, fmt.Errorf("sqlcipher decrypt failed: %w\n%s", err, out)
	}

	data, err := os.ReadFile(plainPath)
	os.Remove(plainPath)
	if err != nil {
		return nil, fmt.Errorf("read decrypted DB: %w", err)
	}
	if len(data) < 100 || string(data[:6]) != "SQLite" {
		return nil, fmt.Errorf("decrypted DB is not valid SQLite (got %d bytes)", len(data))
	}

	return data, nil
}

func (l *LocalBackend) WriteFactoryDB(data []byte) error {
	return os.WriteFile(filepath.Join(l.basePath, "KARAOKE", "MusubiDevice.db"), data, 0644)
}

func (l *LocalBackend) WriteFactoryDBFromPlain(plain []byte) error {
	plainPath := filepath.Join(os.TempDir(), "musubi-matrix-plain.db")
	encPath := filepath.Join(os.TempDir(), "musubi-matrix-enc.db")
	defer os.Remove(plainPath)
	defer os.Remove(encPath)

	if err := os.WriteFile(plainPath, plain, 0644); err != nil {
		return err
	}

	key, err := DBKey()
	if err != nil {
		return err
	}

	// Re-encrypt using sqlcipher CLI with v3-compatible settings
	query := fmt.Sprintf(
		"ATTACH DATABASE '%s' AS e KEY '%s'; PRAGMA e.cipher_page_size = 1024; PRAGMA e.kdf_iter = 64000; PRAGMA e.cipher_hmac_algorithm = HMAC_SHA1; PRAGMA e.cipher_kdf_algorithm = PBKDF2_HMAC_SHA1; SELECT sqlcipher_export('e'); DETACH DATABASE e;",
		encPath, key,
	)
	cmd := exec.Command("sqlcipher", plainPath, query)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("sqlcipher encrypt: %w\n%s", err, out)
	}

	encData, err := os.ReadFile(encPath)
	if err != nil {
		return err
	}

	return os.WriteFile(filepath.Join(l.basePath, "KARAOKE", "MusubiDevice.db"), encData, 0644)
}

func (l *LocalBackend) ReadUserDB() ([]byte, error) {
	return os.ReadFile(filepath.Join(l.basePath, "USER", "userlist.db"))
}

func (l *LocalBackend) WriteUserDB(data []byte) error {
	return os.WriteFile(filepath.Join(l.basePath, "USER", "userlist.db"), data, 0644)
}

func (l *LocalBackend) ReadFile(path string) ([]byte, error) {
	return os.ReadFile(path)
}

func (l *LocalBackend) WriteFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create directory %s: %w", dir, err)
	}
	return os.WriteFile(path, data, 0644)
}

func (l *LocalBackend) DeleteFile(path string) error {
	return os.Remove(path)
}

func (l *LocalBackend) ListDir(path string) ([]string, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names, nil
}

func (l *LocalBackend) MkdirAll(path string) error {
	return os.MkdirAll(path, 0755)
}

func (l *LocalBackend) FileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func (l *LocalBackend) SongDir() string {
	return filepath.Join(l.basePath, "SONG")
}

func (l *LocalBackend) UserDir() string {
	return filepath.Join(l.basePath, "USER")
}

func (l *LocalBackend) KaraokeDir() string {
	return filepath.Join(l.basePath, "KARAOKE")
}

func (l *LocalBackend) RecDir() string {
	return filepath.Join(l.basePath, "REC")
}

func (l *LocalBackend) Mode() string {
	return "local"
}

func (l *LocalBackend) Target() string {
	return l.basePath
}

// Ensure LocalBackend paths are cleaned for consistent behavior.
func cleanPath(base, rel string) string {
	return filepath.Clean(filepath.Join(base, rel))
}

// unused but kept for reference: splits output lines like ADB backend
func splitLines(s string) []string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	var result []string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" {
			result = append(result, line)
		}
	}
	return result
}
