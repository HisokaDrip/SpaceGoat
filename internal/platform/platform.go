// Package platform wraps the operating-system specific bits: drives, the
// Recycle Bin, Explorer, elevation and the list of folders Windows needs.
package platform

import (
	"path/filepath"
	"strings"
)

// Drive describes one mounted volume.
type Drive struct {
	Path  string `json:"path"`
	Label string `json:"label"`
	FS    string `json:"fs"`
	Kind  string `json:"kind"` // fixed, removable, network, cdrom, ram
	Total int64  `json:"total"`
	Free  int64  `json:"free"`
}

// IsProtected reports whether deleting path could break the system or the
// user's profile. SpaceGoat refuses to delete these from the explorer.
func IsProtected(path string) bool {
	p := normalize(path)
	if p == "" {
		return true
	}
	vol := filepath.VolumeName(path)
	if vol != "" && strings.EqualFold(strings.TrimRight(path, `\/`), vol) {
		return true // drive root
	}
	for _, e := range protectedExact() {
		if p == e {
			return true
		}
	}
	for _, s := range protectedTree() {
		if p == s || strings.HasPrefix(p, s+string(filepath.Separator)) {
			return true
		}
	}
	// Special entries that live in the root of any drive.
	if vol != "" {
		rest := strings.TrimPrefix(p, strings.ToLower(vol)+string(filepath.Separator))
		first := strings.SplitN(rest, string(filepath.Separator), 2)[0]
		switch first {
		case "system volume information", "$recycle.bin", "pagefile.sys", "hiberfil.sys", "swapfile.sys",
			"dumpstack.log.tmp", "bootmgr", "bootnxt", "$windows.~bt", "$windows.~ws", "$winreagent", "recovery", "boot":
			return true
		}
	}
	return false
}

func normalize(p string) string {
	if p == "" {
		return ""
	}
	p = filepath.Clean(p)
	if filepath.Separator == '\\' {
		p = strings.ToLower(p)
	}
	return strings.TrimRight(p, `\/`)
}
