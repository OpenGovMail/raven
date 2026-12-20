package response

import (
	"fmt"
	"strings"
)

// addressToken represents a mailbox or a named group.
// For a mailbox, groupName is empty and value holds the address.
// For a group, value holds the member list, which may be empty.
type addressToken struct {
	groupName string
	value     string
}

// BuildEnvelope builds an ENVELOPE structure from a raw message
// ENVELOPE format: (date subject from sender reply-to to cc bcc in-reply-to message-id)
// This follows RFC 3501 Section 7.4.2 ENVELOPE structure
func BuildEnvelope(rawMsg string) string {
	// Extract all required headers
	date := extractHeader(rawMsg, "Date")
	subject := extractHeader(rawMsg, "Subject")
	from := extractHeader(rawMsg, "From")
	sender := extractHeader(rawMsg, "Sender")
	replyTo := extractHeader(rawMsg, "Reply-To")
	to := extractHeader(rawMsg, "To")
	cc := extractHeader(rawMsg, "Cc")
	bcc := extractHeader(rawMsg, "Bcc")
	inReplyTo := extractHeader(rawMsg, "In-Reply-To")
	messageID := extractHeader(rawMsg, "Message-ID")

	// Apply RFC defaults
	// If sender is empty, use from address
	if sender == "" {
		sender = from
	}
	// If reply-to is empty, use from address
	if replyTo == "" {
		replyTo = from
	}

	// Build ENVELOPE structure according to RFC 3501
	envelope := fmt.Sprintf("ENVELOPE (%s %s %s %s %s %s %s %s %s %s)",
		QuoteOrNIL(date),
		QuoteOrNIL(subject),
		parseAddressList(from),
		parseAddressList(sender),
		parseAddressList(replyTo),
		parseAddressList(to),
		parseAddressList(cc),
		parseAddressList(bcc),
		QuoteOrNIL(inReplyTo),
		QuoteOrNIL(messageID),
	)

	return envelope
}

// extractHeader extracts a header value from a raw message
// Handles header folding (continuation lines) per RFC 2822
func extractHeader(rawMsg string, headerName string) string {
	lines := strings.Split(rawMsg, "\n")
	headerNameUpper := strings.ToUpper(headerName)
	var headerValue strings.Builder
	inHeader := false

	for _, line := range lines {
		line = strings.TrimRight(line, "\r")

		// Empty line marks end of headers
		if line == "" {
			break
		}

		// Check if this is a continuation line (starts with space or tab)
		if len(line) > 0 && (line[0] == ' ' || line[0] == '\t') {
			if inHeader {
				headerValue.WriteString(" ")
				headerValue.WriteString(strings.TrimSpace(line))
			}
			continue
		}

		// New header line - parse header name
		colonIdx := strings.Index(line, ":")
		if colonIdx != -1 {
			currentHeader := strings.TrimSpace(line[:colonIdx])
			if strings.ToUpper(currentHeader) == headerNameUpper {
				inHeader = true
				headerValue.WriteString(strings.TrimSpace(line[colonIdx+1:]))
			} else {
				inHeader = false
			}
		}
	}

	return headerValue.String()
}

// QuoteOrNIL quotes a string for IMAP response or returns NIL if empty
// Exported for reuse in other response builders
func QuoteOrNIL(str string) string {
	if str == "" {
		return "NIL"
	}
	// Escape special characters per IMAP spec
	str = strings.ReplaceAll(str, "\\", "\\\\")
	str = strings.ReplaceAll(str, "\"", "\\\"")
	return fmt.Sprintf("\"%s\"", str)
}

// unquoteDisplayName removes surrounding quotes and decodes
// blackslash escapes so that QuoteOrNIL escapes the name only once.
// It leaves the unquoted names unchanged.
func unquoteDisplayName(name string) string {
	if len(name) < 2 || name[0] != '"' || name[len(name)-1] != '"' {
		return name
	}

	var builder strings.Builder
	escaped := false

	for _, ch := range name[1 : len(name)-1] {
		switch {
		case escaped:
			// Append the escaped character
			builder.WriteRune(ch)
			// Reset the escaped flag
			escaped = false
		case ch == '\\':
			escaped = true
		default:
			builder.WriteRune(ch)
		}
	}
	// The last quote is escaped, so preserve the unterminated name.
	if escaped {
		return name
	}
	return builder.String()
}

// parseAddressList parses an address header into IMAP address list format
// Address list format: ((name route mailbox host) (name route mailbox host) ...) or NIL
// Per RFC 3501 Section 7.4.2
func parseAddressList(addresses string) string {
	if addresses == "" {
		return "NIL"
	}

	// Split the address lists while preserving quoted names,
	// comments, source routes and address groups.
	addrs := splitAddressList(addresses)
	var addrStructs []string

	for _, addr := range addrs {
		if addr.groupName != "" {
			groupName := unquoteDisplayName(addr.groupName)

			memberList := splitAddressList(addr.value)

			// IMAP uses the mailbox field for the group name and an all-NIL
			// address to end the group. Even an empty group needs both markers.
			groupStart := fmt.Sprintf("(NIL NIL %s NIL)", QuoteOrNIL(groupName))
			addrStructs = append(addrStructs, groupStart)

			for _, member := range memberList {
				addrStructs = append(addrStructs, parseSingleAddress(member.value))
			}

			groupEnd := "(NIL NIL NIL NIL)"
			addrStructs = append(addrStructs, groupEnd)

			continue
		}

		addrStructs = append(addrStructs, parseSingleAddress(addr.value))
	}

	if len(addrStructs) == 0 {
		return "NIL"
	}

	return "(" + strings.Join(addrStructs, " ") + ")"
}

// splitAddressList splits a header at top-level commas, keeping each
// group in a single token for parseAddressList to expand.
// For example, "team: a@x.y, b@x.y;, c@x.y" yields a group and a mailbox.
func splitAddressList(addresses string) []addressToken {
	var result []addressToken
	groupName := ""

	inQuotes := false
	escaped := false
	inAngle := false
	inGroup := false
	inDomainLiteral := false
	afterGroup := false
	commentDepth := 0
	start := 0

	for i, ch := range addresses {
		// An escaped delimiter is part of the text. Leave it in the token.
		if escaped {
			escaped = false
			continue
		}

		if ch == '\\' && (inQuotes || commentDepth > 0 || inDomainLiteral) {
			escaped = true
			continue
		}

		// Colons in IPv6 domain literals must not start an address group.
		if inDomainLiteral {
			if ch == ']' {
				inDomainLiteral = false
			}
			continue
		}

		if ch == '[' && !inQuotes && commentDepth == 0 {
			inDomainLiteral = true
			continue
		}

		if ch == '"' && commentDepth == 0 {
			inQuotes = !inQuotes
			continue
		}

		if ch == '(' && !inQuotes {
			commentDepth++
			continue
		}

		// Angle brackets can enclose a source route with its own commas and colon.
		if ch == '<' && !inQuotes && commentDepth == 0 {
			inAngle = true
			continue
		}

		if ch == '>' && !inQuotes && commentDepth == 0 {
			inAngle = false
			continue
		}

		if ch == ')' && !inQuotes && commentDepth > 0 {
			commentDepth--

			// Skip a group's trailing comment only after its outermost
			// parenthesis closes.
			if afterGroup && commentDepth == 0 {
				start = i + 1
			}
			continue
		}

		if inQuotes || commentDepth > 0 || inAngle {
			continue
		}

		switch {
		case ch == ':' && !inGroup:
			inGroup = true
			groupName = strings.TrimSpace(addresses[start:i])
			start = i + 1

		case ch == ';' && inGroup:
			groupMembers := strings.TrimSpace(addresses[start:i])
			result = append(result, addressToken{
				groupName: groupName,
				value:     groupMembers,
			})
			groupName = ""
			inGroup = false
			afterGroup = true
			start = i + 1

		case ch == ',' && !inGroup:
			afterGroup = false
			address := strings.TrimSpace(addresses[start:i])
			if address != "" {
				result = append(result, addressToken{value: address})
			}
			start = i + 1
		}
	}

	// The last mailbox may have no trailing comma.
	address := strings.TrimSpace(addresses[start:])
	if address != "" {
		result = append(result, addressToken{value: address})
	}

	return result
}

// parseSingleAddress formats one mailbox as an IMAP address tuple
// in (name route mailbox host) order.
func parseSingleAddress(addr string) string {
	// Parse address formats:
	// "Name <email@domain.com>" or just "email@domain.com"
	name := ""
	email := addr
	route := ""

	start := strings.Index(addr, "<")
	end := strings.Index(addr, ">")

	if start >= 0 && end > start {
		name = strings.TrimSpace(addr[:start])
		email = addr[start+1 : end]
		name = unquoteDisplayName(name)

		// In <@relay.x.y:user@x.y>, the first @ belogs to the route.
		if strings.HasPrefix(email, "@") {
			before, after, found := strings.Cut(email, ":")
			if found {
				route, email = before, after
			}
		}
	} else {
		// Some mailers use a trailing comment as the display name,
		// e.g., "user@example.com (Display Name)"
		start := strings.Index(addr, "(")
		end := strings.LastIndex(addr, ")")

		if start >= 0 && end > start && end == len(addr)-1 {
			email = strings.TrimSpace(addr[:start])
			name = strings.TrimSpace(addr[start+1 : end])
		}
	}

	mailbox, host, _ := strings.Cut(email, "@")

	return fmt.Sprintf("(%s %s %s %s)",
		QuoteOrNIL(name),
		QuoteOrNIL(route),
		QuoteOrNIL(mailbox),
		QuoteOrNIL(host),
	)
}
