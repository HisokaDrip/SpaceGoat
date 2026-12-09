//go:build !windows

package junk

import "time"

// Non-Windows categories exist so the UI can be exercised in the dev harness.
func platformDefs() []Def {
	return []Def{
		{ID: "user_temp", Name: "Temporary files", Group: "System", Safety: "safe", Default: true,
			Desc:    "Leftovers in /tmp older than 2 hours.",
			Targets: []Target{{Pattern: `/tmp/spacegoat-demo-temp`, MinAge: 0}}},
		{ID: "recycle", Name: "Recycle Bin", Group: "System", Safety: "caution", Special: "recyclebin",
			Desc: "Things you deleted earlier. Once emptied they can't be restored."},
		{ID: "pip", Name: "pip cache", Group: "Developer & AI", Safety: "caution",
			Desc: "Python package downloads.", Targets: []Target{{Pattern: `$HOME/.cache/pip`}}},
		{ID: "npm", Name: "npm cache", Group: "Developer & AI", Safety: "caution",
			Desc: "Package downloads kept by npm.", Targets: []Target{{Pattern: `$HOME/.npm/_cacache`}}},
		{ID: "gobuild", Name: "Go build cache", Group: "Developer & AI", Safety: "caution",
			Desc: "Compiler cache.", Targets: []Target{{Pattern: `$HOME/.cache/go-build`, MinAge: time.Hour}}},
		{ID: "chrome", Name: "Chrome cache", Group: "Browsers", Safety: "safe", Default: true,
			Desc: "Saved copies of websites.", Targets: []Target{{Pattern: `$HOME/.cache/google-chrome/*/Cache`}}},
	}
}
