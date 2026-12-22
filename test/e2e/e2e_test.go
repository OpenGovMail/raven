package e2e

import (
	"testing"

	"raven/test/helpers"
)

// TestFixtureLoading tests that all fixtures can be loaded correctly
func TestFixtureLoading(t *testing.T) {
	fixtures := []struct {
		name    string
		loader  func(*testing.T) []byte
		minSize int
	}{
		{"Simple Email", helpers.LoadSimpleEmail, 100},
		{"Multipart Email", helpers.LoadMultipartEmail, 200},
		{"Email with Attachment", helpers.LoadEmailWithAttachment, 300},
		{"HTML Email", helpers.LoadHTMLEmail, 500},
		{"Multi-recipient Email", helpers.LoadMultiRecipientEmail, 400},
		{"Unicode Email", helpers.LoadUnicodeEmail, 800},
		{"Large Email", helpers.LoadLargeEmail, 2000},
	}

	for _, fixture := range fixtures {
		t.Run(fixture.name, func(t *testing.T) {
			data := fixture.loader(t)
			if len(data) < fixture.minSize {
				t.Errorf("Fixture %s too small: got %d bytes, expected at least %d",
					fixture.name, len(data), fixture.minSize)
			}
			t.Logf("Loaded %s: %d bytes", fixture.name, len(data))
		})
	}

	// Test configuration fixtures
	t.Run("TestUsers", func(t *testing.T) {
		config := helpers.LoadTestUsers(t)
		if config["domains"] == nil {
			t.Error("Test users config missing domains")
		}
		t.Log("Test users configuration loaded successfully")
	})

	t.Run("MailboxStructures", func(t *testing.T) {
		config := helpers.LoadMailboxStructures(t)
		if config["mailbox_structures"] == nil {
			t.Error("Mailbox structures config missing mailbox_structures")
		}
		t.Log("Mailbox structures configuration loaded successfully")
	})

	t.Run("TestConfig", func(t *testing.T) {
		config := helpers.LoadTestConfig(t)
		if len(config) < 100 {
			t.Error("Test config too small")
		}
		t.Logf("Test configuration loaded: %d bytes", len(config))
	})
}
