package utils

import (
	"strings"
	"testing"
)

func TestCalculateNewFlags_ReplaceFlags(t *testing.T) {
	currentFlags := "\\Seen \\Flagged"
	newFlags := []string{"\\Answered", "\\Draft"}
	operation := "FLAGS"

	result := CalculateNewFlags(currentFlags, newFlags, operation)

	if strings.Contains(result, "\\Seen") {
		t.Error("Old flags should be removed with FLAGS operation")
	}
	if strings.Contains(result, "\\Flagged") {
		t.Error("Old flags should be removed with FLAGS operation")
	}
	if !strings.Contains(result, "\\Answered") {
		t.Error("Expected \\Answered flag")
	}
	if !strings.Contains(result, "\\Draft") {
		t.Error("Expected \\Draft flag")
	}
}

func TestCalculateNewFlags_ReplaceWithEmpty(t *testing.T) {
	currentFlags := "\\Seen \\Flagged"
	newFlags := []string{}
	operation := "FLAGS"

	result := CalculateNewFlags(currentFlags, newFlags, operation)

	if result != "" {
		t.Errorf("Expected empty flags, got '%s'", result)
	}
}

func TestCalculateNewFlags_RecentPreservedOnReplace(t *testing.T) {
	currentFlags := `\Recent`
	newFlags := []string{`\Seen`}
	operation := "FLAGS"

	result := CalculateNewFlags(currentFlags, newFlags, operation)

	if !strings.Contains(result, `\Recent`) {
		t.Errorf("Expected existing \\Recent flag to be preserved on FLAGS, got %q", result)
	}
	if !strings.Contains(result, `\Seen`) {
		t.Errorf("Expected \\Seen flag, got %q", result)
	}
}

func TestCalculateNewFlags_ReplaceCannotAddRecent(t *testing.T) {
	currentFlags := `\Seen`
	newFlags := []string{`\Answered`, `\Recent`, `\recent`}
	operation := "FLAGS"

	result := CalculateNewFlags(currentFlags, newFlags, operation)

	if strings.Contains(strings.ToLower(result), `\recent`) {
		t.Errorf("\\Recent should not be added via FLAGS operation, got %q", result)
	}
	if !strings.Contains(result, `\Answered`) {
		t.Errorf("Expected \\Answered flag, got %q", result)
	}
}

func TestCalculateNewFlags_AddFlags(t *testing.T) {
	currentFlags := "\\Seen"
	newFlags := []string{"\\Flagged", "\\Answered"}
	operation := "+FLAGS"

	result := CalculateNewFlags(currentFlags, newFlags, operation)

	if !strings.Contains(result, "\\Seen") {
		t.Error("Expected existing \\Seen flag to remain")
	}
	if !strings.Contains(result, "\\Flagged") {
		t.Error("Expected \\Flagged flag to be added")
	}
	if !strings.Contains(result, "\\Answered") {
		t.Error("Expected \\Answered flag to be added")
	}
}

func TestCalculateNewFlags_AddFlagsToEmpty(t *testing.T) {
	currentFlags := ""
	newFlags := []string{"\\Seen", "\\Flagged"}
	operation := "+FLAGS"

	result := CalculateNewFlags(currentFlags, newFlags, operation)

	if !strings.Contains(result, "\\Seen") {
		t.Error("Expected \\Seen flag")
	}
	if !strings.Contains(result, "\\Flagged") {
		t.Error("Expected \\Flagged flag")
	}
}

func TestCalculateNewFlags_AddDuplicateFlags(t *testing.T) {
	currentFlags := "\\Seen"
	newFlags := []string{"\\Seen", "\\Flagged"}
	operation := "+FLAGS"

	result := CalculateNewFlags(currentFlags, newFlags, operation)

	// Should not duplicate \\Seen
	seenCount := strings.Count(result, "\\Seen")
	if seenCount > 1 {
		t.Errorf("Expected \\Seen to appear once, appeared %d times", seenCount)
	}
	if !strings.Contains(result, "\\Flagged") {
		t.Error("Expected \\Flagged flag")
	}
}

func TestCalculateNewFlags_AddRecentIgnored(t *testing.T) {
	currentFlags := "\\Seen"
	newFlags := []string{"\\Recent", "\\recent", "\\Flagged"}
	operation := "+FLAGS"

	result := CalculateNewFlags(currentFlags, newFlags, operation)

	if strings.Contains(strings.ToLower(result), "\\recent") {
		t.Errorf("\\Recent should not be added (server-managed), got %q", result)
	}
	if !strings.Contains(result, "\\Seen") {
		t.Error("Expected \\Seen flag to remain")
	}
	if !strings.Contains(result, "\\Flagged") {
		t.Error("Expected \\Flagged flag")
	}
}

func TestCalculateNewFlags_RemoveFlags(t *testing.T) {
	currentFlags := "\\Seen \\Flagged \\Answered"
	newFlags := []string{"\\Flagged"}
	operation := "-FLAGS"

	result := CalculateNewFlags(currentFlags, newFlags, operation)

	if strings.Contains(result, "\\Flagged") {
		t.Error("\\Flagged should be removed")
	}
	if !strings.Contains(result, "\\Seen") {
		t.Error("Expected \\Seen flag to remain")
	}
	if !strings.Contains(result, "\\Answered") {
		t.Error("Expected \\Answered flag to remain")
	}
}

func TestCalculateNewFlags_RemoveNonExistentFlag(t *testing.T) {
	currentFlags := "\\Seen"
	newFlags := []string{"\\Flagged"}
	operation := "-FLAGS"

	result := CalculateNewFlags(currentFlags, newFlags, operation)

	if !strings.Contains(result, "\\Seen") {
		t.Error("Expected \\Seen flag to remain")
	}
	if strings.Contains(result, "\\Flagged") {
		t.Error("\\Flagged should not appear (wasn't there to begin with)")
	}
}

func TestCalculateNewFlags_RemoveAllFlags(t *testing.T) {
	currentFlags := "\\Seen \\Flagged"
	newFlags := []string{"\\Seen", "\\Flagged"}
	operation := "-FLAGS"

	result := CalculateNewFlags(currentFlags, newFlags, operation)

	if result != "" {
		t.Errorf("Expected empty result, got '%s'", result)
	}
}

func TestCalculateNewFlags_RemoveRecentIgnored(t *testing.T) {
	currentFlags := "\\Seen \\Recent"
	newFlags := []string{"\\Recent", "\\recent"}
	operation := "-FLAGS"

	result := CalculateNewFlags(currentFlags, newFlags, operation)

	// Should not remove \\Recent (server-managed)
	if !strings.Contains(result, "\\Recent") {
		t.Errorf("Expected \\Recent to remain, got %q", result)
	}
	if !strings.Contains(result, "\\Seen") {
		t.Error("Expected \\Seen to remain")
	}
}

func TestCalculateNewFlags_UnknownOperation(t *testing.T) {
	currentFlags := "\\Seen"
	newFlags := []string{"\\Flagged"}
	operation := "UNKNOWN"

	result := CalculateNewFlags(currentFlags, newFlags, operation)

	// Should return current flags unchanged for unknown operation
	if !strings.Contains(result, "\\Seen") {
		t.Error("Expected original flags to remain for unknown operation")
	}
	if strings.Contains(result, "\\Flagged") {
		t.Error("New flags should not be added for unknown operation")
	}
}

func TestCalculateNewFlags_EmptyCurrentFlags(t *testing.T) {
	currentFlags := ""
	newFlags := []string{"\\Seen"}
	operation := "FLAGS"

	result := CalculateNewFlags(currentFlags, newFlags, operation)

	if !strings.Contains(result, "\\Seen") {
		t.Error("Expected \\Seen flag")
	}
}

func TestCalculateNewFlags_CaseInsensitive(t *testing.T) {
	tests := []struct {
		name      string
		current   string
		newFlags  []string
		operation string
		want      string
	}{
		{
			name:      "remove keyword with different case",
			current:   `$Important \Seen`,
			newFlags:  []string{`$important`},
			operation: "-FLAGS",
			want:      `\Seen`,
		},
		{
			name:      "remove system flag with different case",
			current:   `\Seen \Flagged`,
			newFlags:  []string{`\seen`},
			operation: "-FLAGS",
			want:      `\Flagged`,
		},
		{
			name:      "add keyword with different case does not duplicate",
			current:   `$Important`,
			newFlags:  []string{`$important`, `$IMPORTANT`},
			operation: "+FLAGS",
			want:      `$Important`,
		},
		{
			name:      "add system flag with different case does not duplicate",
			current:   `\Seen`,
			newFlags:  []string{`\seen`, `\SEEN`},
			operation: "+FLAGS",
			want:      `\Seen`,
		},
		{
			name:      "replace flags deduplicates case variants",
			current:   `\Seen`,
			newFlags:  []string{`$Important`, `$important`},
			operation: "FLAGS",
			want:      `$Important`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := CalculateNewFlags(tc.current, tc.newFlags, tc.operation); got != tc.want {
				t.Errorf("CalculateNewFlags(%q, %v, %q) = %q, want %q", tc.current, tc.newFlags, tc.operation, got, tc.want)
			}
		})
	}
}

func TestHasFlag(t *testing.T) {
	tests := []struct {
		name   string
		flags  string
		target string
		want   bool
	}{
		{name: "empty flags", flags: "", target: `\Seen`, want: false},
		{name: "exact match", flags: `\Seen`, target: `\Seen`, want: true},
		{name: "case-insensitive match", flags: `\Answered \seen \Flagged`, target: `\Seen`, want: true},
		{name: "prefix substring does not match", flags: `\SeenCustom`, target: `\Seen`, want: false},
		{name: "suffix substring does not match", flags: `$Not\Seen`, target: `\Seen`, want: false},
		{name: "substring alongside real flag matches", flags: `\SeenCustom \SEEN`, target: `\Seen`, want: true},
		{name: "keyword whole-token case-insensitive", flags: `$Important $NotImportant`, target: `$important`, want: true},
		{name: "keyword substring does not match", flags: `$NotImportant`, target: `Important`, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := HasFlag(tc.flags, tc.target); got != tc.want {
				t.Errorf("HasFlag(%q, %q) = %v, want %v", tc.flags, tc.target, got, tc.want)
			}
		})
	}
}

func TestWithRecentFlag(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "empty input",
			input:    "",
			expected: `\Recent`,
		},
		{
			name:     "preserves existing flags",
			input:    `\Seen`,
			expected: `\Seen \Recent`,
		},
		{
			name:     "deduplicates client-supplied recent",
			input:    `\Recent \Seen \Recent`,
			expected: `\Seen \Recent`,
		},
		{
			name:     "strips case-insensitive recent",
			input:    `\recent`,
			expected: `\Recent`,
		},
		{
			name:     "strips mixed-case recent alongside other flags",
			input:    `\recent \Seen \RECENT`,
			expected: `\Seen \Recent`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := WithRecentFlag(tc.input); got != tc.expected {
				t.Errorf("WithRecentFlag(%q) = %q, want %q", tc.input, got, tc.expected)
			}
		})
	}
}

func TestGetMailboxAttributes_Drafts(t *testing.T) {
	result := GetMailboxAttributes("Drafts")
	expected := "\\Drafts"

	if result != expected {
		t.Errorf("Expected %s, got %s", expected, result)
	}
}

func TestGetMailboxAttributes_Trash(t *testing.T) {
	result := GetMailboxAttributes("Trash")
	expected := "\\Trash"

	if result != expected {
		t.Errorf("Expected %s, got %s", expected, result)
	}
}

func TestGetMailboxAttributes_Sent(t *testing.T) {
	result := GetMailboxAttributes("Sent")
	expected := "\\Sent"

	if result != expected {
		t.Errorf("Expected %s, got %s", expected, result)
	}
}

func TestGetMailboxAttributes_INBOX(t *testing.T) {
	result := GetMailboxAttributes("INBOX")
	expected := "\\Unmarked"

	if result != expected {
		t.Errorf("Expected %s, got %s", expected, result)
	}
}

func TestGetMailboxAttributes_Default(t *testing.T) {
	result := GetMailboxAttributes("CustomFolder")
	expected := "\\Unmarked"

	if result != expected {
		t.Errorf("Expected %s for custom folder, got %s", expected, result)
	}
}

func TestGetMailboxAttributes_EmptyName(t *testing.T) {
	result := GetMailboxAttributes("")
	expected := "\\Unmarked"

	if result != expected {
		t.Errorf("Expected %s for empty name, got %s", expected, result)
	}
}
