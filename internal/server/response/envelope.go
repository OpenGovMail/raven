package response

import (
	"fmt"
	"strings"
	"unicode"
)

// addressToken represents a mailbox or a named group.
// For a mailbox, groupName is empty and value holds the address.
// For a group, value holds the member list, which may be empty.
type addressToken struct {
	groupName string
	value     string
}

// addressScanState tracks quoted strings, escaped characters,
// nested comments and domain literals while scanning an address.
type addressScanState struct {
	inQuotes        bool
	escaped         bool
	commentDepth    int
	inDomainLiteral bool
}

// advance updates the scan state for a single character in an
// address header. Delimiters inside quoted strings, comments and
// domain literals are treated according to their surrounding context.
func (s *addressScanState) advance(ch rune) {
	// An escaped character has no structural meaning.
	if s.escaped {
		s.escaped = false
		return
	}

	// A backslash escapes the next character inside quoted strings,
	// comments and domain literals.
	if ch == '\\' && (s.inQuotes || s.commentDepth > 0 || s.inDomainLiteral) {
		s.escaped = true
		return
	}

	// Ignore structural delimiters inside domain literals until
	// an unescaped closing bracket is encountered.
	if s.inDomainLiteral {
		if ch == ']' {
			s.inDomainLiteral = false
		}
		return
	}

	// A domain literal can begin outside quoted strings and comments.
	if ch == '[' && !s.inQuotes && s.commentDepth == 0 {
		s.inDomainLiteral = true
		return
	}

	// Quotation marks inside comments are part of the comment text.
	if ch == '"' && s.commentDepth == 0 {
		s.inQuotes = !s.inQuotes
		return
	}

	// Parentheses inside quoted strings are part of the quoted text.
	if ch == '(' && !s.inQuotes {
		s.commentDepth++
		return
	}

	// Track nested comments and ignore unmatched closing parentheses.
	if ch == ')' && !s.inQuotes && s.commentDepth > 0 {
		s.commentDepth--
	}
}

// isProtected reports whether the scanner is inside a quoted
// string, comment or domain literal.
func (s *addressScanState) isProtected() bool {
	return s.inQuotes || s.commentDepth > 0 || s.inDomainLiteral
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

// decodeQuotedPairs decodes backslash-escaped characters in quoted
// strings and comments. It preserves the original value and returns
// false if the input ends with a dangling escape.
func decodeQuotedPairs(value string) (string, bool) {
	var builder strings.Builder
	escaped := false

	for _, ch := range value {
		switch {
		case escaped:
			builder.WriteRune(ch)
			escaped = false
		case ch == '\\':
			escaped = true
		default:
			builder.WriteRune(ch)
		}
	}

	// Preserve malformed input rather than returning a partial result.
	if escaped {
		return value, false
	}

	return builder.String(), true
}

// unquoteDisplayName removes surrounding quotes and decodes
// blackslash escapes so that QuoteOrNIL escapes the name only once.
// It leaves the unquoted names unchanged.
func unquoteDisplayName(name string) string {
	if len(name) < 2 || name[0] != '"' || name[len(name)-1] != '"' {
		return name
	}

	// Decode escaped characters after removing the surrounding quotes.
	decoded, ok := decodeQuotedPairs(name[1 : len(name)-1])
	if !ok {
		// Preserve the original name if the closing quote is escaped.
		return name
	}

	return decoded
}

// stripComments removes comments outside quoted strings and domain
// literals. It collapses intervening whitespace and comments into a
// single space while preserving whitespace inside quoted strings.
func stripComments(value string) string {
	var state addressScanState
	var builder strings.Builder
	pendingSpace := false

	for _, ch := range value {
		previousDepth := state.commentDepth
		state.advance(ch)

		// Skip comment content and its enclosing parentheses,
		// including nested comments.
		if previousDepth > 0 || state.commentDepth > 0 {
			pendingSpace = true
			continue
		}

		// Defer whitespace outside protected sections to avoid
		// introducing duplicate spaces when removing comments.
		if !state.isProtected() && unicode.IsSpace(ch) {
			pendingSpace = true
			continue
		}

		// Insert a separator only between existing and incoming
		// content to avoid leading and trailing whitespace.
		if pendingSpace && builder.Len() > 0 {
			builder.WriteByte(' ')
		}

		pendingSpace = false
		builder.WriteRune(ch)
	}

	return builder.String()
}

// isCommentOnly reports whether an address contains only complete
// comments and optional whitespace.
func isCommentOnly(addr string) bool {
	var state addressScanState
	hasComment := false

	for _, ch := range addr {
		if state.commentDepth == 0 {
			// Ignore whitespace between comments.
			if unicode.IsSpace(ch) {
				continue
			}

			// Any other character outside a comment indicates
			// that the address contains additional content.
			if ch != '(' {
				return false
			}

			hasComment = true
		}

		state.advance(ch)
	}

	return hasComment && state.commentDepth == 0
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
			groupName := unquoteDisplayName(stripComments(addr.groupName))

			memberList := splitAddressList(addr.value)

			// IMAP uses the mailbox field for the group name and an all-NIL
			// address to end the group. Even an empty group needs both markers.
			groupStart := fmt.Sprintf("(NIL NIL %s NIL)", QuoteOrNIL(groupName))
			addrStructs = append(addrStructs, groupStart)

			for _, member := range memberList {
				// Comments alone do not represent a group member.
				if isCommentOnly(member.value) {
					continue
				}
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
	var state addressScanState

	groupName := ""
	inAngle := false
	inGroup := false
	afterGroup := false
	start := 0

	for i, ch := range addresses {
		previousDepth := state.commentDepth
		state.advance(ch)

		// Skip trailing comments after an address group once
		// the outermost comment has closed.
		if afterGroup && previousDepth == 1 && state.commentDepth == 0 {
			start = i + 1
			continue
		}

		// Ignore delimiters inside quoted strings, comments
		// and domain literals.
		if state.isProtected() {
			continue
		}

		// Angle brackets can enclose source routes containing
		// commas and colons.
		if ch == '<' {
			inAngle = true
			continue
		}

		if ch == '>' {
			inAngle = false
			continue
		}

		if inAngle {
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
				result = append(result, addressToken{
					value: address,
				})
			}

			start = i + 1
		}
	}

	// Treat the end of the header as the end of an underminated group.
	if inGroup {
		groupMembers := strings.TrimSpace(addresses[start:])
		result = append(result, addressToken{
			groupName: groupName,
			value:     groupMembers,
		})

		return result
	}

	// The last mailbox may have no trailing comma.
	address := strings.TrimSpace(addresses[start:])
	if address != "" {
		result = append(result, addressToken{
			value: address,
		})
	}

	return result
}

// findAngledBounds returns the indices of the opening and closing
// angle brackets outside quoted strings, comments and domain literals.
// It returns -1, -1 if no complete pair is found.
func findAngledBounds(addr string) (int, int) {
	start := -1
	var state addressScanState

	for i, ch := range addr {
		state.advance(ch)

		// Ignore angle brackets inside protected sections.
		if state.isProtected() {
			continue
		}

		switch {
		case ch == '<' && start == -1:
			start = i
		case ch == '>' && start != -1:
			return start, i
		}
	}

	return -1, -1
}

// findTrailingCommentBounds returns the indices of the opening and
// closing parentheses of a trailing comment in a trimmed address.
// It ignores parentheses inside quoted strings and domain literals.
// It returns -1, -1 if no complete trailing comment is found.
func findTrailingCommentBounds(addr string) (int, int) {
	start := -1
	var state addressScanState

	for i, ch := range addr {
		previousDepth := state.commentDepth
		state.advance(ch)

		// Record the beginning of the outermost comment.
		// Nested comments must not overwrite the starting position.
		if previousDepth == 0 && state.commentDepth == 1 {
			start = i
			continue
		}

		// A trailing comment must close at the end of the address.
		if previousDepth == 1 && state.commentDepth == 0 && i == len(addr)-1 {
			return start, i
		}
	}

	return -1, -1
}

// indexUnprotected returns the byte index of the first delimiter
// outside quoted strings, comments and domain literals.
// It returns -1 if no unprotected delimiter is found.
func indexUnprotected(value string, delimiter rune) int {
	var state addressScanState

	for i, ch := range value {
		state.advance(ch)

		if ch == delimiter && !state.isProtected() {
			return i
		}
	}

	return -1
}

// splitSourceRoute separates an optional source route from an email
// address, ignoring colons inside quoted strings, comments and domain
// literals. If no route separator is found, it returns an empty route
// and the trimmed address.
func splitSourceRoute(email string) (route, address string) {
	email = strings.TrimSpace(email)

	// A source route begins with an at-sign.
	if !strings.HasPrefix(email, "@") {
		return "", email
	}

	if i := indexUnprotected(email, ':'); i >= 0 {
		return strings.TrimSpace(email[:i]), strings.TrimSpace(email[i+1:])
	}

	return "", email
}

// / parseSingleAddress formats one mailbox as an IMAP address tuple
// in (name route mailbox host) order.
func parseSingleAddress(addr string) string {
	name := ""
	email := addr
	route := ""

	start, end := findAngledBounds(addr)
	if start >= 0 && end > start {
		// Remove comments outside quoted text before decoding the name.
		name = unquoteDisplayName(stripComments(addr[:start]))

		// Extract the optional source route from the angle address.
		route, email = splitSourceRoute(addr[start+1 : end])
	} else {
		// Some mailers use a trailing comment as the display name,
		// e.g., "user@example.com (Display Name)".
		start, end := findTrailingCommentBounds(addr)
		if start >= 0 && end > start {
			email = strings.TrimSpace(addr[:start])

			// Decode escaped characters in the comment before IMAP quoting.
			comment := strings.TrimSpace(addr[start+1 : end])
			name, _ = decodeQuotedPairs(comment)
		}
	}

	// Once the display name is extracted, remaining comments belong
	// to neither the mailbox nor the host.
	if strings.Contains(email, "(") {
		email = stripComments(email)
	}

	// An at-sign inside a quoted local part belongs to the mailbox.
	mailbox, host := email, ""
	if i := indexUnprotected(email, '@'); i >= 0 {
		mailbox = strings.TrimSpace(email[:i])
		host = strings.TrimSpace(email[i+1:])
	}

	return fmt.Sprintf("(%s %s %s %s)",
		QuoteOrNIL(name),
		QuoteOrNIL(route),
		QuoteOrNIL(mailbox),
		QuoteOrNIL(host),
	)
}
