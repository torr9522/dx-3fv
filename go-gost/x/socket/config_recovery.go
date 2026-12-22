package socket

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// DefaultRuntimeConfigPath returns the JSON runtime config file path eligible
// for startup corruption quarantine (default "gost.json" when cfgFile is empty).
func DefaultRuntimeConfigPath(explicitCfgFile string) string {
	if trimmed := strings.TrimSpace(explicitCfgFile); trimmed != "" {
		if strings.HasSuffix(strings.ToLower(trimmed), ".json") {
			return trimmed
		}
		return ""
	}
	return "gost.json"
}

// QuarantineCorruptJSONConfig checks a JSON runtime config file before GOST
// parses it. If the file contains invalid JSON, it is renamed to
// "<path>.corrupt.<unix_nano>" and replaced with "{}\n" so the Agent can boot,
// reconnect to Panel, and receive a full runtime resync instead of crash-looping.
func QuarantineCorruptJSONConfig(path string) (bool, string, error) {
	info, statErr := os.Stat(path)
	if statErr != nil {
		if errors.Is(statErr, os.ErrNotExist) {
			return false, "", nil
		}
		return false, "", statErr
	}
	if !info.Mode().IsRegular() {
		return false, "", nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, "", nil
		}
		return false, "", err
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return false, "", nil
	}
	if json.Valid(raw) {
		return false, "", nil
	}
	backupPath, err := BackupAndResetRuntimeConfig(path)
	if err != nil {
		return false, "", err
	}
	return true, backupPath, nil
}

// BackupAndResetRuntimeConfig renames an unparseable runtime config file aside
// and writes an empty JSON object in its place, preserving original permissions.
func BackupAndResetRuntimeConfig(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", os.ErrInvalid
	}
	perm := info.Mode().Perm()
	if perm == 0 {
		perm = 0600
	}
	backupPath := fmt.Sprintf("%s.corrupt.%d", path, time.Now().UnixNano())
	if err := os.Rename(path, backupPath); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte("{}\n"), perm); err != nil {
		return backupPath, err
	}
	return backupPath, nil
}
