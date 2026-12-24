package utils

import (
	"slices"
	"strings"
)

// CalculateNewFlags determines the new flags based on the operation.
func CalculateNewFlags(currentFlags string, newFlags []string, operation string) string {
	flagMap := make(map[string]string)
	for flag := range strings.FieldsSeq(currentFlags) {
		key := strings.ToLower(flag)
		if _, exists := flagMap[key]; !exists {
			flagMap[key] = flag
		}
	}

	switch operation {
	case "FLAGS":
		_, wasRecent := flagMap[`\recent`]
		flagMap = make(map[string]string)
		if wasRecent {
			flagMap[`\recent`] = `\Recent`
		}
		for _, flag := range newFlags {
			key := strings.ToLower(flag)
			if key == `\recent` {
				continue
			}
			if _, exists := flagMap[key]; !exists {
				flagMap[key] = flag
			}
		}

	case "+FLAGS":
		for _, flag := range newFlags {
			key := strings.ToLower(flag)
			if key == `\recent` {
				continue
			}
			if _, exists := flagMap[key]; !exists {
				flagMap[key] = flag
			}
		}

	case "-FLAGS":
		for _, flag := range newFlags {
			key := strings.ToLower(flag)
			if key != `\recent` {
				delete(flagMap, key)
			}
		}
	}

	flags := make([]string, 0, len(flagMap))
	for _, flag := range flagMap {
		flags = append(flags, flag)
	}
	slices.Sort(flags)

	return strings.Join(flags, " ")
}

// HasFlag reports whether target appears as a whitespace-separated flag token (case-insensitive).
func HasFlag(flags, target string) bool {
	for flag := range strings.FieldsSeq(flags) {
		if strings.EqualFold(flag, target) {
			return true
		}
	}
	return false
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
