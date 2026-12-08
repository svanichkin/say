package app

import (
	"io"
	"os"
	"path/filepath"
	"strings"
)

// initLogSink opens the log file. role ("client" or "server") is part of the
// file name, so a client and a server started from the same binary and
// config do not write into one file.
func initLogSink(configPath, role string, logEnabled bool) (io.Writer, func() error, string, error) {
	if !logEnabled {
		return nil, nil, "", nil
	}
	logPath, err := resolveLogPath(configPath, role, logEnabled)
	if err != nil {
		return nil, nil, "", err
	}
	dir := filepath.Dir(logPath)
	if dir == "" {
		dir = "."
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, nil, "", err
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, nil, logPath, err
	}
	closeFn := func() error {
		return f.Close()
	}
	return f, closeFn, logPath, nil
}

func resolveLogPath(configPath, role string, logEnabled bool) (string, error) {
	if logEnabled {
		exePath, err := os.Executable()
		if err != nil {
			return "", err
		}
		if resolvedExePath, err := filepath.EvalSymlinks(exePath); err == nil && resolvedExePath != "" {
			exePath = resolvedExePath
		}
		name := strings.TrimSpace(filepath.Base(configPath))
		if name == "" || name == "." || name == string(filepath.Separator) {
			name = "say"
		}
		ext := filepath.Ext(name)
		if ext != "" {
			name = strings.TrimSuffix(name, ext)
		}
		if name == "" {
			name = "say"
		}
		return filepath.Join(filepath.Dir(exePath), name+"-"+role+".log"), nil
	}

	dir := filepath.Dir(configPath)
	if dir == "" {
		dir = "."
	}
	return filepath.Join(dir, "say-"+role+".log"), nil
}
