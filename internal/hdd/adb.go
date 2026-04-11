package hdd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ADBBackend implements HDD via ADB commands to a networked device.
type ADBBackend struct {
	target     string // host:port for adb -s
	songDir    string
	userDir    string
	karaokeDir string
	recDir     string
}

// NewADB connects to the device at the given host via ADB and returns an ADBBackend.
func NewADB(host string) (*ADBBackend, error) {
	target := host + ":5555"
	cmd := exec.Command("adb", "connect", target)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("adb connect %s failed: %w\n%s", target, err, out)
	}
	output := string(out)
	if !strings.Contains(output, "connected") && !strings.Contains(output, "already connected") {
		return nil, fmt.Errorf("adb connect %s: unexpected output: %s", target, output)
	}
	root, err := detectKaraokeRoot(target)
	if err != nil {
		return nil, err
	}
	return &ADBBackend{
		target:     target,
		songDir:    root + "/SONG",
		userDir:    root + "/USER",
		karaokeDir: root + "/KARAOKE",
		recDir:     root + "/REC",
	}, nil
}

// detectKaraokeRoot finds which partition under /mnt/sda contains the KARAOKE
// directory. Different device revisions use sda1, sda5, etc.
func detectKaraokeRoot(target string) (string, error) {
	cmd := exec.Command("adb", "-s", target, "shell", "ls /mnt/sda")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("list /mnt/sda: %w\n%s", err, out)
	}
	for _, part := range strings.Fields(string(out)) {
		part = strings.TrimSpace(part)
		if !strings.HasPrefix(part, "sda") {
			continue
		}
		root := "/mnt/sda/" + part
		probe := exec.Command("adb", "-s", target, "shell", "test -d "+root+"/KARAOKE && echo yes")
		pOut, _ := probe.CombinedOutput()
		if strings.TrimSpace(string(pOut)) == "yes" {
			return root, nil
		}
	}
	return "", fmt.Errorf("no partition under /mnt/sda contains a KARAOKE directory")
}

func (a *ADBBackend) adb(args ...string) *exec.Cmd {
	full := append([]string{"-s", a.target}, args...)
	return exec.Command("adb", full...)
}

func (a *ADBBackend) ReadFactoryDB() ([]byte, error) {
	return a.pullFile(a.karaokeDir + "/MusubiDevice.db")
}

func (a *ADBBackend) ReadFactoryDBDecrypted() ([]byte, error) {
	// Decrypt ON the device using its sqlcipher, then pull the plain DB
	tmpRemote := a.userDir + "/_matrix_temp_plain.db"
	defer a.DeleteFile(tmpRemote)

	key, err := DBKey()
	if err != nil {
		return nil, err
	}

	query := fmt.Sprintf(
		`sqlcipher '%s/MusubiDevice.db' "PRAGMA key='%s'; ATTACH DATABASE '%s' AS p KEY ''; SELECT sqlcipher_export('p'); DETACH DATABASE p;"`,
		a.karaokeDir, key, tmpRemote)

	cmd := a.adb("shell", query)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("decrypt on device: %w\n%s", err, out)
	}

	return a.pullFile(tmpRemote)
}

func (a *ADBBackend) WriteFactoryDB(data []byte) error {
	return a.pushFile(data, a.karaokeDir+"/MusubiDevice.db")
}

func (a *ADBBackend) WriteFactoryDBFromPlain(plain []byte) error {
	// Push plain DB to device, re-encrypt ON the device, replace the original
	tmpPlain := a.userDir + "/_matrix_temp_plain.db"
	tmpEnc := a.userDir + "/_matrix_temp_enc.db"
	defer a.DeleteFile(tmpPlain)
	defer a.DeleteFile(tmpEnc)

	if err := a.pushFile(plain, tmpPlain); err != nil {
		return fmt.Errorf("push plain DB: %w", err)
	}

	key, err := DBKey()
	if err != nil {
		return err
	}

	query := fmt.Sprintf(
		`sqlcipher '%s' "ATTACH DATABASE '%s' AS e KEY '%s'; SELECT sqlcipher_export('e'); DETACH DATABASE e;"`,
		tmpPlain, tmpEnc, key)

	cmd := a.adb("shell", query)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("encrypt on device: %w\n%s", err, out)
	}

	// Replace the original
	cmd = a.adb("shell", fmt.Sprintf("cp '%s' '%s/MusubiDevice.db'", tmpEnc, a.karaokeDir))
	out, err = cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("replace DB: %w\n%s", err, out)
	}

	return nil
}

func (a *ADBBackend) ReadUserDB() ([]byte, error) {
	return a.pullFile(a.userDir + "/userlist.db")
}

func (a *ADBBackend) WriteUserDB(data []byte) error {
	return a.pushFile(data, a.userDir+"/userlist.db")
}

func (a *ADBBackend) ReadFile(path string) ([]byte, error) {
	return a.pullFile(path)
}

func (a *ADBBackend) WriteFile(path string, data []byte) error {
	return a.pushFile(data, path)
}

func (a *ADBBackend) DeleteFile(path string) error {
	cmd := a.adb("shell", "rm", "-f", path)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("adb rm %s: %w\n%s", path, err, out)
	}
	return nil
}

func (a *ADBBackend) ListDir(path string) ([]string, error) {
	cmd := a.adb("shell", "ls", path)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("adb ls %s: %w\n%s", path, err, out)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	var result []string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" {
			result = append(result, line)
		}
	}
	return result, nil
}

func (a *ADBBackend) MkdirAll(path string) error {
	cmd := a.adb("shell", "mkdir", "-p", path)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("adb mkdir -p %s: %w\n%s", path, err, out)
	}
	return nil
}

func (a *ADBBackend) FileExists(path string) bool {
	cmd := a.adb("shell", "test", "-e", path, "&&", "echo", "yes")
	out, _ := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)) == "yes"
}

func (a *ADBBackend) SongDir() string    { return a.songDir }
func (a *ADBBackend) UserDir() string    { return a.userDir }
func (a *ADBBackend) KaraokeDir() string { return a.karaokeDir }
func (a *ADBBackend) RecDir() string     { return a.recDir }
func (a *ADBBackend) Mode() string       { return "adb" }
func (a *ADBBackend) Target() string     { return a.target }

// pullFile uses adb pull to copy a remote file to a temp file, reads it, and cleans up.
func (a *ADBBackend) pullFile(remotePath string) ([]byte, error) {
	tmpFile, err := os.CreateTemp("", "musubi-adb-pull-*")
	if err != nil {
		return nil, fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmpFile.Name()
	tmpFile.Close()
	defer os.Remove(tmpPath)

	cmd := a.adb("pull", remotePath, tmpPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("adb pull %s: %w\n%s", remotePath, err, out)
	}
	return os.ReadFile(tmpPath)
}

// pushFile writes data to a temp file, then uses adb push to copy it to the device.
func (a *ADBBackend) pushFile(data []byte, remotePath string) error {
	tmpFile, err := os.CreateTemp("", "musubi-adb-push-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)

	if _, err := tmpFile.Write(data); err != nil {
		tmpFile.Close()
		return fmt.Errorf("write temp file: %w", err)
	}
	tmpFile.Close()

	// Ensure the remote directory exists.
	remoteDir := filepath.Dir(remotePath)
	mkdirCmd := a.adb("shell", "mkdir", "-p", remoteDir)
	mkdirCmd.Run() // best effort

	cmd := a.adb("push", tmpPath, remotePath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("adb push to %s: %w\n%s", remotePath, err, out)
	}
	return nil
}
