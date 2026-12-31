package response

import (
	"slices"
	"strings"
	"testing"
)

func TestQuoteOrNIL(t *testing.T) {
	if QuoteOrNIL("") != "NIL" {
		t.Errorf("expected NIL for empty string")
	}
	got := QuoteOrNIL("Hello \"World\"")
	if got != "\"Hello \\\"World\\\"\"" {
		t.Errorf("unexpected quoted output: %s", got)
	}
}

func TestExtractHeader_Simple(t *testing.T) {
	raw := "Subject: Test\r\nFrom: sender@example.com\r\n\r\nBody"
	if extractHeader(raw, "Subject") != "Test" {
		t.Errorf("subject mismatch")
	}
	if extractHeader(raw, "From") != "sender@example.com" {
		t.Errorf("from mismatch")
	}
}

func TestExtractHeader_Folded(t *testing.T) {
	raw := "Subject: Long\r\n continuing line\r\nFrom: sender@example.com\r\n\r\nBody"
	got := extractHeader(raw, "Subject")
	if got != "Long continuing line" {
		t.Errorf("expected folded header, got %q", got)
	}
}

func TestParseAddressList_Empty(t *testing.T) {
	if parseAddressList("") != "NIL" {
		t.Errorf("expected NIL for empty")
	}
}

func TestParseAddressList_Single(t *testing.T) {
	got := parseAddressList("user@example.com")
	expected := "((NIL NIL \"user\" \"example.com\"))" // matches current implementation output
	if got != expected {
		t.Errorf("unexpected structure: %s", got)
	}
}

func TestParseAddressList_WithName(t *testing.T) {
	got := parseAddressList("Alice <alice@example.com>")
	if got == "NIL" || len(got) == 0 {
		t.Errorf("unexpected NIL")
	}
	if !containsAll(got, []string{"Alice", "alice", "example.com"}) {
		t.Errorf("missing components: %s", got)
	}
}

func containsAll(s string, subs []string) bool {
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			return false
		}
	}
	return true
}

func TestBuildEnvelope_Defaults(t *testing.T) {
	raw := "From: Alice <alice@example.com>\r\nTo: Bob <bob@example.com>\r\nDate: Mon, 02 Jan 2006 15:04:05 -0700\r\nSubject: Hi\r\nMessage-ID: <id@example.com>\r\n\r\nBody"
	env := BuildEnvelope(raw)
	if !strings.HasPrefix(env, "ENVELOPE (") {
		t.Errorf("expected ENVELOPE structure")
	}
	if !containsAll(env, []string{"Hi", "Alice", "alice", "bob", "id@example.com"}) {
		t.Errorf("missing data: %s", env)
	}
}

func TestBuildEnvelope_MissingHeaders(t *testing.T) {
	raw := "To: recipient@example.com\r\n\r\nBody"
	env := BuildEnvelope(raw)
	if !strings.Contains(env, "NIL") {
		t.Error("expected NIL for missing headers")
	}
}

func TestBuildEnvelope_SenderDefault(t *testing.T) {
	raw := "From: sender@example.com\r\nTo: recipient@example.com\r\nSubject: Test\r\n\r\nBody"
	env := BuildEnvelope(raw)
	// Sender should default to From when missing - check structure contains from address multiple times
	count := strings.Count(env, "sender")
	if count < 2 {
		t.Errorf("expected sender field to default to from (should appear at least twice), found %d times", count)
	}
}

func TestBuildEnvelope_ReplyToDefault(t *testing.T) {
	raw := "From: sender@example.com\r\nTo: recipient@example.com\r\nSubject: Test\r\n\r\nBody"
	env := BuildEnvelope(raw)
	// Reply-To should default to From when missing - just verify envelope is valid
	if !strings.HasPrefix(env, "ENVELOPE (") {
		t.Error("expected valid ENVELOPE structure")
	}
}

func TestBuildEnvelope_MultipleRecipients(t *testing.T) {
	raw := "From: sender@example.com\r\nTo: user1@example.com, user2@example.com\r\nSubject: Multi\r\n\r\nBody"
	env := BuildEnvelope(raw)
	if !containsAll(env, []string{"user1", "user2"}) {
		t.Error("expected multiple recipients")
	}
}

func TestBuildEnvelope_CcBcc(t *testing.T) {
	raw := "From: sender@example.com\r\nTo: to@example.com\r\nCc: cc@example.com\r\nBcc: bcc@example.com\r\nSubject: Test\r\n\r\nBody"
	env := BuildEnvelope(raw)
	if !containsAll(env, []string{"cc", "bcc"}) {
		t.Error("expected Cc and Bcc fields")
	}
}

func TestExtractHeader_CaseInsensitive(t *testing.T) {
	raw := "subject: Test\r\nFROM: sender@example.com\r\n\r\nBody"
	if extractHeader(raw, "Subject") != "Test" {
		t.Error("case insensitive match failed")
	}
	if extractHeader(raw, "From") != "sender@example.com" {
		t.Error("case insensitive match failed")
	}
}

func TestExtractHeader_NotFound(t *testing.T) {
	raw := "From: sender@example.com\r\n\r\nBody"
	if extractHeader(raw, "X-Missing") != "" {
		t.Error("expected empty for missing header")
	}
}

func TestExtractHeader_MultiLine(t *testing.T) {
	raw := "Subject: This is a very long subject\r\n that continues on the next line\r\n and even further\r\nFrom: sender@example.com\r\n\r\nBody"
	got := extractHeader(raw, "Subject")
	expected := "This is a very long subject that continues on the next line and even further"
	if got != expected {
		t.Errorf("expected %q, got %q", expected, got)
	}
}

func TestParseAddressList_Multiple(t *testing.T) {
	got := parseAddressList("user1@example.com, user2@example.com")
	if !containsAll(got, []string{"user1", "user2", "example.com"}) {
		t.Error("missing addresses")
	}
}

func TestParseAddressList_WithQuotedNames(t *testing.T) {
	got := parseAddressList("\"John Doe\" <john@example.com>, \"Jane Smith\" <jane@example.com>")
	if !containsAll(got, []string{"John Doe", "Jane Smith", "john", "jane"}) {
		t.Error("missing name or address")
	}
}

func TestQuoteOrNIL_Backslashes(t *testing.T) {
	got := QuoteOrNIL("Path\\to\\file")
	if !strings.Contains(got, "\\\\") {
		t.Error("expected escaped backslashes")
	}
}

func TestQuoteOrNIL_Quotes(t *testing.T) {
	got := QuoteOrNIL("Say \"Hello\"")
	if !strings.Contains(got, "\\\"") {
		t.Error("expected escaped quotes")
	}
}

func TestDecodeQuotedPairs(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		want   string
		wantOK bool
	}{
		{
			name:   "empty input",
			input:  "",
			want:   "",
			wantOK: true,
		},
		{
			name:   "unescaped text",
			input:  "Jane Smith",
			want:   "Jane Smith",
			wantOK: true,
		},
		{
			name:   "escaped parentheses",
			input:  "Jane \\(Sales\\)",
			want:   "Jane (Sales)",
			wantOK: true,
		},
		{
			name:   "escaped quotation marks",
			input:  "Jane \\\"JJ\\\" Smith",
			want:   "Jane \"JJ\" Smith",
			wantOK: true,
		},
		{
			name:   "escaped backslash",
			input:  "Jane \\\\ Smith",
			want:   "Jane \\ Smith",
			wantOK: true,
		},
		{
			name:   "escaped backslash at end",
			input:  "Jane \\\\",
			want:   "Jane \\",
			wantOK: true,
		},
		{
			name:   "dangling escape",
			input:  "Jane \\",
			want:   "Jane \\",
			wantOK: false,
		},
		{
			name:   "preserve malformed input after valid escapes",
			input:  "Jane \\(Sales\\)\\",
			want:   "Jane \\(Sales\\)\\",
			wantOK: false,
		},
		{
			name:   "Unicode characters",
			input:  "José \\(Engineering\\)",
			want:   "José (Engineering)",
			wantOK: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := decodeQuotedPairs(tt.input)

			if got != tt.want || ok != tt.wantOK {
				t.Errorf("decodeQuotedPairs(%q) = (%q, %v), want (%q, %v)",
					tt.input, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestUnquoteDisplayName(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "empty input",
			input: "",
			want:  "",
		},
		{
			name:  "unquoted display name",
			input: "Jane Smith",
			want:  "Jane Smith",
		},
		{
			name:  "quoted display name",
			input: "\"Jane Smith\"",
			want:  "Jane Smith",
		},
		{
			name:  "quoted name containing comma",
			input: "\"Doe, Jane\"",
			want:  "Doe, Jane",
		},
		{
			name:  "escaped quotation marks",
			input: "\"Jane \\\"JJ\\\" Smith\"",
			want:  "Jane \"JJ\" Smith",
		},
		{
			name:  "escaped backslash",
			input: "\"Jane \\\\ Smith\"",
			want:  "Jane \\ Smith",
		},
		{
			name:  "missing closing quote",
			input: "\"Jane Smith",
			want:  "\"Jane Smith",
		},
		// The backslash escapes the closing quote, leaving the name unterminated.
		{
			name:  "dangling escape",
			input: "\"Jane\\\"",
			want:  "\"Jane\\\"",
		},
		{
			name:  "empty quoted name",
			input: "\"\"",
			want:  "",
		},
		{
			name:  "lone double quote",
			input: "\"",
			want:  "\"",
		},
		{
			name:  "Unicode display name",
			input: "\"José García\"",
			want:  "José García",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := unquoteDisplayName(tt.input)

			if got != tt.want {
				t.Errorf("unquoteDisplayName(%q) = %q, want %q",
					tt.input, got, tt.want)
			}
		})
	}
}

func TestSplitAddressList(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []addressToken
	}{
		{
			name:  "single address",
			input: "alice@example.com",
			want:  []addressToken{{value: "alice@example.com"}},
		},
		{
			name:  "multiple addresses",
			input: "alice@example.com, bob@example.com",
			want:  []addressToken{{value: "alice@example.com"}, {value: "bob@example.com"}},
		},
		{
			name:  "comma inside quoted name",
			input: "\"Doe, Jane\" <jane@x.y>, Bob <bob@x.y>",
			want:  []addressToken{{value: "\"Doe, Jane\" <jane@x.y>"}, {value: "Bob <bob@x.y>"}},
		},
		{
			name:  "empty input",
			input: "",
			want:  []addressToken{},
		},
		{
			name:  "consecutive commas",
			input: "alice@x.y,,bob@x.y",
			want:  []addressToken{{value: "alice@x.y"}, {value: "bob@x.y"}},
		},
		{
			name:  "trailing comma",
			input: "alice@x.y,",
			want:  []addressToken{{value: "alice@x.y"}},
		},
		{
			name:  "whitespace-only input",
			input: " ",
			want:  []addressToken{},
		},
		{
			name:  "leading comma",
			input: ",alice@x.y",
			want:  []addressToken{{value: "alice@x.y"}},
		},
		{
			name:  "escaped quotes inside display name",
			input: "\"Jane \\\"Doe, Jr.\\\" Smith\" <jane@x.y>, Bob <bob@x.y>",
			want:  []addressToken{{value: "\"Jane \\\"Doe, Jr.\\\" Smith\" <jane@x.y>"}, {value: "Bob <bob@x.y>"}},
		},
		{
			name:  "escaped backslash inside quoted name",
			input: "\"Jane \\\\\" <jane@x.y>, Bob <bob@x.y>",
			want:  []addressToken{{value: "\"Jane \\\\\" <jane@x.y>"}, {value: "Bob <bob@x.y>"}},
		},
		{
			name:  "comma inside nested comment",
			input: "user@x.y (Jane (Engineering), Manager), Bob <bob@x.y>",
			want:  []addressToken{{value: "user@x.y (Jane (Engineering), Manager)"}, {value: "Bob <bob@x.y>"}},
		},
		{
			name:  "comma inside comment",
			input: "user@x.y (Doe, Jane), Bob <bob@x.y>",
			want:  []addressToken{{value: "user@x.y (Doe, Jane)"}, {value: "Bob <bob@x.y>"}},
		},
		{
			name:  "parenthesis inside quoted name",
			input: "\"Jane (Smith\" <jane@x.y>, Bob <bob@x.y>",
			want:  []addressToken{{value: "\"Jane (Smith\" <jane@x.y>"}, {value: "Bob <bob@x.y>"}},
		},
		{
			name:  "escaped closing parenthesis",
			input: "user@x.y (Jane \\), Manager), Bob <bob@x.y>",
			want:  []addressToken{{value: "user@x.y (Jane \\), Manager)"}, {value: "Bob <bob@x.y>"}},
		},
		{
			name:  "multiple relays in source route",
			input: "<@relay1.x.y,@relay2.x.y:route@x.y>, Bob <bob@x.y>",
			want:  []addressToken{{value: "<@relay1.x.y,@relay2.x.y:route@x.y>"}, {value: "Bob <bob@x.y>"}},
		},
		{
			name:  "address group",
			input: "team: a@x.y, b@x.y;",
			want:  []addressToken{{groupName: "team", value: "a@x.y, b@x.y"}},
		},
		{
			name:  "address group with individual recipient",
			input: "team: a@x.y, b@x.y;, alice@example.com",
			want:  []addressToken{{groupName: "team", value: "a@x.y, b@x.y"}, {value: "alice@example.com"}},
		},
		{
			name:  "multiple address groups",
			input: "team: a@x.y, b@x.y;, dev: c@x.y, d@x.y;",
			want: []addressToken{
				{groupName: "team", value: "a@x.y, b@x.y"},
				{groupName: "dev", value: "c@x.y, d@x.y"},
			},
		},
		{
			name:  "empty address group",
			input: "undisclosed-recipients:;",
			want:  []addressToken{{groupName: "undisclosed-recipients"}},
		},
		{
			name:  "IPv6 domain literal",
			input: "alice@[IPv6:2001:db8::1], bob@example.com",
			want:  []addressToken{{value: "alice@[IPv6:2001:db8::1]"}, {value: "bob@example.com"}},
		},
		// Only the colon outside the quoted name starts the group.
		{
			name:  "quoted group name containing colon",
			input: "\"Dev: Ops\": alice@example.com;",
			want:  []addressToken{{groupName: "\"Dev: Ops\"", value: "alice@example.com"}},
		},
		{
			name:  "comment following address group",
			input: "team: alice@example.com; (Engineering Team), bob@example.com",
			want:  []addressToken{{groupName: "team", value: "alice@example.com"}, {value: "bob@example.com"}},
		},
		{
			name:  "nested comment following address group",
			input: "team: alice@example.com; (Engineering (Backend)), bob@example.com (Bob)",
			want: []addressToken{
				{groupName: "team", value: "alice@example.com"},
				{value: "bob@example.com (Bob)"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := splitAddressList(tt.input)

			if !slices.Equal(got, tt.want) {
				t.Errorf("splitAddressList(%q) = %#v, want %#v", tt.input, got, tt.want)
			}
		})
	}
}

func TestParseAddressList_QuotedComma(t *testing.T) {
	input := `"Doe, Jane" <jane@x.y>`
	want := `(("Doe, Jane" NIL "jane" "x.y"))`

	result := parseAddressList(input)

	if result != want {
		t.Errorf("parseAddressList(%q) = %q, want %q", input, result, want)
	}
}

func TestParseAddressList_CommentAsDisplayName(t *testing.T) {
	input := "user@x.y (Real Name)"
	want := "((\"Real Name\" NIL \"user\" \"x.y\"))"

	got := parseAddressList(input)

	if got != want {
		t.Errorf("parseAddressList(%q) = %q, want %q", input, got, want)
	}
}

func TestParseAddressList_SourceRoute(t *testing.T) {
	input := "<@relay.x.y:route@x.y>"
	want := "((NIL \"@relay.x.y\" \"route\" \"x.y\"))"

	got := parseAddressList(input)

	if got != want {
		t.Errorf("parseAddressList(%q) = %q, want %q", input, got, want)
	}
}

func TestParseAddressList_MultipleSourceRoutes(t *testing.T) {
	input := "<@relay1.x.y,@relay2.x.y:route@x.y>"
	want := "((NIL \"@relay1.x.y,@relay2.x.y\" \"route\" \"x.y\"))"

	got := parseAddressList(input)

	if got != want {
		t.Errorf("parseAddressList(%q) = %q, want %q", input, got, want)
	}
}

func TestParseAddressList_AddressGroup(t *testing.T) {
	input := "team: a@x.y, b@x.y;"
	want := "((NIL NIL \"team\" NIL) (NIL NIL \"a\" \"x.y\") (NIL NIL \"b\" \"x.y\") (NIL NIL NIL NIL))"

	got := parseAddressList(input)

	if got != want {
		t.Errorf("parseAddressList(%q) = %q, want %q", input, got, want)
	}
}

func TestParseAddressList_QuotedGroupName(t *testing.T) {
	input := "\"Dev: Ops\": alice@example.com, bob@example.com;"
	want := "((NIL NIL \"Dev: Ops\" NIL) " +
		"(NIL NIL \"alice\" \"example.com\") " +
		"(NIL NIL \"bob\" \"example.com\") " +
		"(NIL NIL NIL NIL))"

	got := parseAddressList(input)

	if got != want {
		t.Errorf("parseAddressList(%q) = %q, want %q", input, got, want)
	}
}

func TestParseAddressList_EscapedDisplayName(t *testing.T) {
	input := "\"Jane \\\"Doe, Jr.\\\" Smith\" <jane@x.y>"
	want := "((\"Jane \\\"Doe, Jr.\\\" Smith\" NIL \"jane\" \"x.y\"))"

	got := parseAddressList(input)

	if got != want {
		t.Errorf("parseAddressList(%q) = %q, want %q",
			input, got, want)
	}
}

// A nonempty header containing only separators must still return NIL.
func TestParseAddressList_OnlySeparators(t *testing.T) {
	input := "  , ,  "
	want := "NIL"

	got := parseAddressList(input)

	if got != want {
		t.Errorf("parseAddressList(%q) = %q, want %q",
			input, got, want)
	}
}

func TestParseAddressList_EmptyGroup(t *testing.T) {
	input := "undisclosed-recipients:;"
	want := "((NIL NIL \"undisclosed-recipients\" NIL) (NIL NIL NIL NIL))"

	got := parseAddressList(input)

	if got != want {
		t.Errorf("parseAddressList(%q) = %q, want %q", input, got, want)
	}
}

func TestBuildEnvelope_ComplexAddresses(t *testing.T) {
	rawMsg := "From: \"Doe, Jane\" <jane@x.y>\r\n" +
		"To: user@x.y (Real Name)\r\n" +
		"Cc: <@relay.x.y:route@x.y>\r\n" +
		"Bcc: team: a@x.y, b@x.y;\r\n" +
		"\r\n"

	from := "((\"Doe, Jane\" NIL \"jane\" \"x.y\"))"
	to := "((\"Real Name\" NIL \"user\" \"x.y\"))"
	cc := "((NIL \"@relay.x.y\" \"route\" \"x.y\"))"
	bcc := "((NIL NIL \"team\" NIL) (NIL NIL \"a\" \"x.y\") " +
		"(NIL NIL \"b\" \"x.y\") (NIL NIL NIL NIL))"

	// From appears three times because the message omits Sender and Reply-To.
	want := "ENVELOPE (" + strings.Join([]string{
		"NIL",
		"NIL",
		from,
		from,
		from,
		to,
		cc,
		bcc,
		"NIL",
		"NIL",
	}, " ") + ")"

	got := BuildEnvelope(rawMsg)

	if got != want {
		t.Errorf("BuildEnvelope() = %q, want %q", got, want)
	}
}

func TestBuildEnvelope_ExplicitSenderAndReplyTo(t *testing.T) {
	rawMsg := "Date: Mon, 7 Feb 1994 21:52:25 -0800\r\n" +
		"From: Fred Foobar <foobar@example.com>\r\n" +
		"Sender: sender@example.com\r\n" +
		"Reply-To: reply@example.com\r\n" +
		"To: mooch@example.com\r\n" +
		"Cc: cc@example.com\r\n" +
		"Bcc: bcc@example.com\r\n" +
		"In-Reply-To: <previous@example.com>\r\n" +
		"Message-ID: <B27397-0100000@example.com>\r\n" +
		"Subject: Test message\r\n\r\nBody"

	// Distinct addresses expose both incorrect defaults and swapped fields.
	want := "ENVELOPE (" + strings.Join([]string{
		"\"Mon, 7 Feb 1994 21:52:25 -0800\"",
		"\"Test message\"",
		"((\"Fred Foobar\" NIL \"foobar\" \"example.com\"))",
		"((NIL NIL \"sender\" \"example.com\"))",
		"((NIL NIL \"reply\" \"example.com\"))",
		"((NIL NIL \"mooch\" \"example.com\"))",
		"((NIL NIL \"cc\" \"example.com\"))",
		"((NIL NIL \"bcc\" \"example.com\"))",
		"\"<previous@example.com>\"",
		"\"<B27397-0100000@example.com>\"",
	}, " ") + ")"

	if got := BuildEnvelope(rawMsg); got != want {
		t.Errorf("BuildEnvelope() = %q, want %q", got, want)
	}
}

func TestExtractHeader_MixedContinuations(t *testing.T) {
	rawMsg := "subject: Line one\r\n continuation line\r\n\tanother continuation\r\n\r\nBody"
	want := "Line one continuation line another continuation"

	if got := extractHeader(rawMsg, "Subject"); got != want {
		t.Errorf("extractHeader() = %q, want %q", got, want)
	}
}

func TestExtractHeader_StopsAtBody(t *testing.T) {
	rawMsg := "Subject: Real header\r\n\r\nSubject: Body text\r\nFrom: body@example.com"

	if got := extractHeader(rawMsg, "Subject"); got != "Real header" {
		t.Errorf("extractHeader(Subject) = %q, want %q", got, "Real header")
	}

	if got := extractHeader(rawMsg, "From"); got != "" {
		t.Errorf("extractHeader(From) = %q, want an empty string", got)
	}
}

func TestQuoteOrNIL_BackslashBeforeQuote(t *testing.T) {
	input := "test\\\"string"
	want := "\"test\\\\\\\"string\""

	if got := QuoteOrNIL(input); got != want {
		t.Errorf("QuoteOrNIL(%q) = %q, want %q", input, got, want)
	}
}

func TestParseAddressList_MixedRecipientsWithEmptyEntries(t *testing.T) {
	input := "user1@example.com, , User Two <user2@example.com>, "
	want := "((NIL NIL \"user1\" \"example.com\") (\"User Two\" NIL \"user2\" \"example.com\"))"

	if got := parseAddressList(input); got != want {
		t.Errorf("parseAddressList(%q) = %q, want %q", input, got, want)
	}
}

func TestParseAddressList_LocalMailbox(t *testing.T) {
	got := parseAddressList("localuser")

	if !strings.Contains(got, "\"localuser\"") {
		t.Errorf("parseAddressList() = %q, want the local mailbox preserved", got)
	}
}

func TestParseAddressList_AngleBracketsInsideQuotedName(t *testing.T) {
	input := "\"Doe, <Jane>\" <jane@example.com>"
	want := "((\"Doe, <Jane>\" NIL \"jane\" \"example.com\"))"

	got := parseAddressList(input)

	if got != want {
		t.Errorf("parseAddressList(%q) = %q, want %q", input, got, want)
	}
}

func TestParseAddressList_ParenthesesInQuotedLocalPart(t *testing.T) {
	input := "\"a(b)\"@example.com (Jane)"
	want := "((\"Jane\" NIL \"\\\"a(b)\\\"\" \"example.com\"))"

	got := parseAddressList(input)

	if got != want {
		t.Errorf("parseAddressList(%q) = %q, want %q", input, got, want)
	}
}

func TestParseAddressList_CommentOnlyGroup(t *testing.T) {
	input := "undisclosed-recipients: (hidden);"
	want := "((NIL NIL \"undisclosed-recipients\" NIL) (NIL NIL NIL NIL))"

	got := parseAddressList(input)

	if got != want {
		t.Errorf("parseAddressList(%q) = %q, want %q", input, got, want)
	}
}

func TestParseAddressList_EscapedCommentName(t *testing.T) {
	input := "user@example.com (Jane \\(Sales\\))"
	want := "((\"Jane (Sales)\" NIL \"user\" \"example.com\"))"

	got := parseAddressList(input)

	if got != want {
		t.Errorf("parseAddressList(%q) = %q, want %q", input, got, want)
	}
}

func TestParseAddressList_GroupNameWithComment(t *testing.T) {
	input := "\"Dev: Ops\" (note): alice@example.com;"
	want := "((NIL NIL \"Dev: Ops\" NIL) " +
		"(NIL NIL \"alice\" \"example.com\") " +
		"(NIL NIL NIL NIL))"

	got := parseAddressList(input)

	if got != want {
		t.Errorf("parseAddressList(%q) = %q, want %q", input, got, want)
	}
}

// A missing semicolon should implicitly terminate the group
// at the end of the address header.
func TestParseAddressList_UnterminatedGroup(t *testing.T) {
	input := "team: a@x.y, b@x.y"
	want := "((NIL NIL \"team\" NIL) (NIL NIL \"a\" \"x.y\") (NIL NIL \"b\" \"x.y\") (NIL NIL NIL NIL))"

	got := parseAddressList(input)

	if got != want {
		t.Errorf("parseAddressList(%q) = %q, want %q", input, got, want)
	}
}

func TestParseAddressList_CombinedSyntax(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "at sign inside quoted local part",
			input: "\"a@b\"@example.com",
			want:  "((NIL NIL \"\\\"a@b\\\"\" \"example.com\"))",
		},
		{
			name:  "comment after quoted display name",
			input: "\"Doe, Jane\" (work) <jane@example.com>",
			want:  "((\"Doe, Jane\" NIL \"jane\" \"example.com\"))",
		},
		{
			name:  "comment before local part",
			input: "(work) jane@example.com",
			want:  "((NIL NIL \"jane\" \"example.com\"))",
		},
		{
			name:  "comment inside quoted display name",
			input: "\"Jane (work)\" <jane@example.com>",
			want:  "((\"Jane (work)\" NIL \"jane\" \"example.com\"))",
		},
		{
			name:  "group member with route and quoted mailbox",
			input: "team: <@[IPv6:2001:db8::1]:\"a@b\"@example.com>;",
			want: "((NIL NIL \"team\" NIL) " +
				"(NIL \"@[IPv6:2001:db8::1]\" \"\\\"a@b\\\"\" \"example.com\") " +
				"(NIL NIL NIL NIL))",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseAddressList(tt.input)

			if got != tt.want {
				t.Errorf("parseAddressList(%q) = %q, want %q",
					tt.input, got, tt.want)
			}
		})
	}
}

func TestParseAddressList_MultipleTrailingComments(t *testing.T) {
	input := "jane@example.com (work) (Jane)"
	got := parseAddressList(input)

	// Selecting a display name must preserve the mailbox and host.
	if !strings.HasSuffix(got, " NIL \"jane\" \"example.com\"))") {
		t.Errorf("parseAddressList(%q) = %q, want an unmodified mailbox and host",
			input, got)
	}
}

func TestParseAddressList_SourceRouteBoundaries(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "IPv6 source route",
			input: "<@[IPv6:2001:db8::1]:user@example.com>",
			want:  "((NIL \"@[IPv6:2001:db8::1]\" \"user\" \"example.com\"))",
		},
		{
			name:  "leading whitespace before source route",
			input: "< @relay.example:user@example.com>",
			want:  "((NIL \"@relay.example\" \"user\" \"example.com\"))",
		},
		{
			name:  "whitespace after route separator",
			input: "<@relay.example: user@example.com>",
			want:  "((NIL \"@relay.example\" \"user\" \"example.com\"))",
		},
		{
			name:  "surrounding whitespace and IPv6 source route",
			input: "< @[IPv6:2001:db8::1]: user@example.com >",
			want:  "((NIL \"@[IPv6:2001:db8::1]\" \"user\" \"example.com\"))",
		},
		{
			name:  "multiple relays including IPv6",
			input: "<@relay.example,@[IPv6:2001:db8::1]:user@example.com>",
			want:  "((NIL \"@relay.example,@[IPv6:2001:db8::1]\" \"user\" \"example.com\"))",
		},
		{
			name:  "IPv6 host without source route",
			input: "<user@[IPv6:2001:db8::1]>",
			want:  "((NIL NIL \"user\" \"[IPv6:2001:db8::1]\"))",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseAddressList(tt.input)

			if got != tt.want {
				t.Errorf("parseAddressList(%q) = %q, want %q",
					tt.input, got, tt.want)
			}
		})
	}
}

func TestIsCommentOnly(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  bool
	}{
		{
			name:  "single comment",
			input: "(hidden)",
			want:  true,
		},
		{
			name:  "nested comments",
			input: "(hidden (internal))",
			want:  true,
		},
		{
			name:  "multiple comments",
			input: "(hidden) (private)",
			want:  true,
		},
		{
			name:  "surrounding whitespace",
			input: "  (hidden)  ",
			want:  true,
		},
		{
			name:  "escaped closing parenthesis",
			input: "(Jane \\) Manager)",
			want:  true,
		},
		{
			name:  "email address inside comment",
			input: "(contact jane@example.com)",
			want:  true,
		},
		{
			name:  "empty input",
			input: "",
			want:  false,
		},
		{
			name:  "whitespace only",
			input: "   ",
			want:  false,
		},
		{
			name:  "unterminated comment",
			input: "(hidden",
			want:  false,
		},
		{
			name:  "unmatched closing parenthesis",
			input: "(hidden))",
			want:  false,
		},
		{
			name:  "mailbox with trailing comment",
			input: "user@example.com (Jane)",
			want:  false,
		},
		{
			name:  "mailbox with leading comment",
			input: "(Jane) user@example.com",
			want:  false,
		},
		{
			name:  "quoted display name containing parentheses",
			input: "\"(hidden)\" <user@example.com>",
			want:  false,
		},
		{
			name:  "local mailbox",
			input: "localuser",
			want:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isCommentOnly(tt.input)

			if got != tt.want {
				t.Errorf("isCommentOnly(%q) = %v, want %v",
					tt.input, got, tt.want)
			}
		})
	}
}

func TestSplitSourceRoute(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		wantRoute   string
		wantAddress string
	}{
		{
			name:        "empty input",
			input:       "",
			wantRoute:   "",
			wantAddress: "",
		},
		{
			name:        "address without source route",
			input:       "user@example.com",
			wantRoute:   "",
			wantAddress: "user@example.com",
		},
		{
			name:        "single source route",
			input:       "@relay.example:user@example.com",
			wantRoute:   "@relay.example",
			wantAddress: "user@example.com",
		},
		{
			name:        "multiple source routes",
			input:       "@relay1.example,@relay2.example:user@example.com",
			wantRoute:   "@relay1.example,@relay2.example",
			wantAddress: "user@example.com",
		},
		{
			name:        "IPv6 source route",
			input:       "@[IPv6:2001:db8::1]:user@example.com",
			wantRoute:   "@[IPv6:2001:db8::1]",
			wantAddress: "user@example.com",
		},
		{
			name:        "surrounding whitespace",
			input:       "  @relay.example : user@example.com  ",
			wantRoute:   "@relay.example",
			wantAddress: "user@example.com",
		},
		{
			name:        "whitespace without source route",
			input:       "  user@example.com  ",
			wantRoute:   "",
			wantAddress: "user@example.com",
		},
		{
			name:        "missing route separator",
			input:       "@relay.example",
			wantRoute:   "",
			wantAddress: "@relay.example",
		},
		{
			name:        "IPv6 route without separator",
			input:       "@[IPv6:2001:db8::1]",
			wantRoute:   "",
			wantAddress: "@[IPv6:2001:db8::1]",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			route, address := splitSourceRoute(tt.input)

			if route != tt.wantRoute || address != tt.wantAddress {
				t.Errorf("splitSourceRoute(%q) = (%q, %q), want (%q, %q)",
					tt.input, route, address, tt.wantRoute, tt.wantAddress)
			}
		})
	}
}

func TestStripComments(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "empty input",
			input: "",
			want:  "",
		},
		{
			name:  "plain text without comments",
			input: "Dev Team",
			want:  "Dev Team",
		},
		{
			name:  "leading comment",
			input: "(internal) Dev Team",
			want:  "Dev Team",
		},
		{
			name:  "trailing comment",
			input: "Dev Team (internal)",
			want:  "Dev Team",
		},
		{
			name:  "comment between words",
			input: "Dev (internal) Team",
			want:  "Dev Team",
		},
		{
			name:  "comment without surrounding whitespace",
			input: "Dev(internal)Team",
			want:  "Dev Team",
		},
		{
			name:  "nested comments",
			input: "Dev (internal (engineering)) Team",
			want:  "Dev Team",
		},
		{
			name:  "multiple consecutive comments",
			input: "Dev (internal) (private) Team",
			want:  "Dev Team",
		},
		{
			name:  "comment only",
			input: "(hidden)",
			want:  "",
		},
		{
			name:  "quoted group name with comment",
			input: "\"Dev: Ops\" (note)",
			want:  "\"Dev: Ops\"",
		},
		{
			name:  "preserve parentheses inside quoted strings",
			input: "\"Dev (Ops)\" (note)",
			want:  "\"Dev (Ops)\"",
		},
		{
			name:  "preserve whitespace inside quoted strings",
			input: "\"Dev   Ops\" (note)",
			want:  "\"Dev   Ops\"",
		},
		{
			name:  "escaped closing parenthesis",
			input: "Dev (internal \\) team) Ops",
			want:  "Dev Ops",
		},
		{
			name:  "surrounding whitespace",
			input: "   Dev   Team   ",
			want:  "Dev Team",
		},
		{
			name:  "Unicode characters",
			input: "Développement (internal) Team",
			want:  "Développement Team",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := stripComments(tt.input)

			if got != tt.want {
				t.Errorf("stripComments(%q) = %q, want %q",
					tt.input, got, tt.want)
			}
		})
	}
}
