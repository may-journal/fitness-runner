package metadata

import (
	"os"
	"strings"
)

// AutomationBotEnv names the org's automation App by its bot login, such as
// acme-automation[bot]. Unset, it is DefaultAutomationBot.
const AutomationBotEnv = "FITNESS_AUTOMATION_BOT"

// DefaultAutomationBot is the automation App's login when
// FITNESS_AUTOMATION_BOT is unset.
const DefaultAutomationBot = "may-journal-automation[bot]"

// AutomationBot is the login FITNESS_AUTOMATION_BOT names, with the [bot]
// suffix added when it is left off, else DefaultAutomationBot.
func AutomationBot() string {
	name := strings.TrimSpace(os.Getenv(AutomationBotEnv))
	if name == "" {
		return DefaultAutomationBot
	}
	return strings.TrimSuffix(name, "[bot]") + "[bot]"
}

// AutomationAuthor is the automation App as gh names a pull request's
// author, such as app/acme-automation.
func AutomationAuthor() string {
	return "app/" + strings.TrimSuffix(AutomationBot(), "[bot]")
}
