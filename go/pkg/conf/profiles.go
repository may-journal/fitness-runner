package conf

import (
	"slices"

	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
)

// currentProfiles is names, which file's profiles key sets, each once and by
// today's name, with a warning for each deprecated one.
func currentProfiles(file string, names []string) (current, warnings []string) {
	for _, name := range names {
		now := currentProfile(name)
		if now != name {
			warnings = append(warnings, file+" sets profiles to "+name+", the old name of "+now+"; write "+now+" instead")
		}
		if !slices.Contains(current, now) {
			current = append(current, now)
		}
	}
	return current, warnings
}

// currentProfile is today's name of the profile a config calls name. An
// empty name stays empty, since a config that sets one made a mistake.
func currentProfile(name string) string {
	if name == "" {
		return ""
	}
	return checkkit.ProfileOf(checkkit.Describe{Profile: name})
}

// renameProfiles gives c's profiles today's names and records a warning for
// each one it renamed. A nil config has none.
func (c *Config) renameProfiles() {
	if c != nil {
		c.Profiles, c.warnings = currentProfiles(FileName, c.Profiles)
	}
}
