package utils

import (
	"database/sql"
	"fmt"
	"strconv"
	"strings"

	"raven/internal/db"
)

// ParseQuotedString parses a quoted string argument, handling both quoted and unquoted strings
func ParseQuotedString(arg string) string {
	if len(arg) == 0 {
		return ""
	}

	// Handle quoted strings
	if arg[0] == '"' && len(arg) >= 2 && arg[len(arg)-1] == '"' {
		return arg[1 : len(arg)-1]
	}

	// Handle unquoted strings (including empty string represented as "")
	if arg == `""` {
		return ""
	}

	return arg
}

// ParseSequenceSetWithDB parses a sequence set and returns message sequence numbers
func ParseSequenceSetWithDB(sequenceSet string, mailboxID int64, userDB *sql.DB) []int {
	totalMessages, err := db.GetMessageCountPerUser(userDB, mailboxID)
	if err != nil {
		return nil
	}
	return ParseSequenceSet(sequenceSet, totalMessages)
}

// ParseSequenceSet expands a sequence set against a mailbox of totalMessages messages.
func ParseSequenceSet(sequenceSet string, totalMessages int) []int {
	var sequences []int
	if totalMessages == 0 {
		return sequences
	}

	// Handle * (last message)
	sequenceSet = strings.ReplaceAll(sequenceSet, "*", fmt.Sprintf("%d", totalMessages))

	// Split by comma for multiple sequences
	parts := strings.Split(sequenceSet, ",")

	for _, part := range parts {
		part = strings.TrimSpace(part)

		// Check if it's a range (e.g., "2:4")
		if strings.Contains(part, ":") {
			rangeParts := strings.Split(part, ":")
			if len(rangeParts) == 2 {
				start, err1 := strconv.Atoi(rangeParts[0])
				end, err2 := strconv.Atoi(rangeParts[1])

				if err1 == nil && err2 == nil && start > 0 && end > 0 {
					if start > end {
						start, end = end, start
					}
					for i := start; i <= end && i <= totalMessages; i++ {
						sequences = append(sequences, i)
					}
				}
			}
		} else {
			// Single message
			num, err := strconv.Atoi(part)
			if err == nil && num > 0 && num <= totalMessages {
				sequences = append(sequences, num)
			}
		}
	}

	return sequences
}

// Contains checks if a slice contains a string
func Contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}
