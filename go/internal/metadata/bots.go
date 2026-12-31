package metadata

import (
	"os"
	"strings"
)

// AutomationBotEnv names the org's automation App by its bot login. The
// reusable workflows pass the org variable of the same name, and their comment
// filter matches only the full login with [bot].
const AutomationBotEnv = "FITNESS_AUTOMATION_BOT"

// DefaultAutomationBot is the login when FITNESS_AUTOMATION_BOT is unset.
const DefaultAutomationBot = "may-journal-automation[bot]"

// AutomationBot is the App's login. It takes the name as gh writes it too, so
// it drops a leading app/ and adds a missing [bot].
func AutomationBot() string {
	name := strings.TrimPrefix(strings.TrimSpace(os.Getenv(AutomationBotEnv)), "app/")
	if name == "" {
		return DefaultAutomationBot
	}
	return strings.TrimSuffix(name, "[bot]") + "[bot]"
}

// AutomationAuthor is the App as gh names a pull request's author.
func AutomationAuthor() string {
	return "app/" + strings.TrimSuffix(AutomationBot(), "[bot]")
}
