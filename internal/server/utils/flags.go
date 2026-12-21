package utils

import (
	"strings"
)

// CalculateNewFlags determines the new flags based on the operation
func CalculateNewFlags(currentFlags string, newFlags []string, operation string) string {
	// Parse current flags into a map
	flagMap := make(map[string]bool)
	if currentFlags != "" {
		for _, flag := range strings.Fields(currentFlags) {
			flagMap[flag] = true
		}
	}

	switch operation {
	case "FLAGS":
		// Replace all flags (except \Recent which server manages)
		wasRecent := false
		for flag := range flagMap {
			if strings.EqualFold(flag, `\Recent`) {
				wasRecent = true
				break
			}
		}
		flagMap = make(map[string]bool)
		if wasRecent {
			flagMap[`\Recent`] = true
		}
		for _, flag := range newFlags {
			if !strings.EqualFold(flag, `\Recent`) {
				flagMap[flag] = true
			}
		}

	case "+FLAGS":
		// Add flags
		for _, flag := range newFlags {
			if !strings.EqualFold(flag, `\Recent`) {
				flagMap[flag] = true
			}
		}

	case "-FLAGS":
		// Remove flags
		for _, flag := range newFlags {
			if !strings.EqualFold(flag, `\Recent`) {
				delete(flagMap, flag)
			}
		}
	}

	// Convert map back to string
	var flags []string
	for flag := range flagMap {
		flags = append(flags, flag)
	}

	return strings.Join(flags, " ")
}

// WithRecentFlag marks a newly arrived message as recent, replacing any client-supplied value.
func WithRecentFlag(flags string) string {
	kept := make([]string, 0, len(strings.Fields(flags))+1)
	for _, flag := range strings.Fields(flags) {
		if !strings.EqualFold(flag, `\Recent`) {
			kept = append(kept, flag)
		}
	}
	kept = append(kept, `\Recent`)
	return strings.Join(kept, " ")
}

// GetMailboxAttributes returns the appropriate attributes for a mailbox
func GetMailboxAttributes(mailboxName string) string {
	switch mailboxName {
	case "Drafts":
		return "\\Drafts"
	case "Trash":
		return "\\Trash"
	case "Sent":
		return "\\Sent"
	case "Spam":
		return "\\Junk"
	case "INBOX":
		return "\\Unmarked"
	default:
		return "\\Unmarked"
	}
}
