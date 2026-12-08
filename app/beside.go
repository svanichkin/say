package app

import (
	"path/filepath"
	"strings"

	"github.com/svanichkin/saycore/conf"
)

// Beside is the file named as the configuration with suffix in place of its
// extension ("" none: no configuration): config.json and "-window.json" give
// config-window.json.
func Beside(args []string, suffix string) string {
	cfg := conf.ConfigPathFromArgs(args)
	if cfg == "" {
		return ""
	}
	return strings.TrimSuffix(cfg, filepath.Ext(cfg)) + suffix
}
