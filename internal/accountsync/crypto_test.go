package accountsync

import (
	"testing"
)

func TestCipher_EncryptDecryptRoundTrip(t *testing.T) {
	cipher, err := NewCipher("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatalf("NewCipher failed: %v", err)
	}

	orig := Credentials{
		"apiKey":    "test-api-key-12345678",
		"apiSecret": "super-secret-value-9876",
	}

	encrypted, err := cipher.EncryptCredentials(orig)
	if err != nil {
		t.Fatalf("EncryptCredentials failed: %v", err)
	}
	if len(encrypted) == 0 {
		t.Fatal("expected non-empty ciphertext")
	}

	decrypted, err := cipher.DecryptCredentials(encrypted)
	if err != nil {
		t.Fatalf("DecryptCredentials failed: %v", err)
	}
	if decrypted["apiKey"] != orig["apiKey"] || decrypted["apiSecret"] != orig["apiSecret"] {
		t.Fatalf("decrypted mismatch: got %+v want %+v", decrypted, orig)
	}
}

func TestMaskCredentialHint(t *testing.T) {
	fields := []CredentialFieldSpec{
		{Key: "apiKey", Label: "API Key", Secret: false},
		{Key: "apiSecret", Label: "API Secret", Secret: true},
	}
	got := MaskCredentialHint(Credentials{
		"apiKey":    "abcdefgh12345678",
		"apiSecret": "should-not-appear",
	}, fields)
	if got != "abcd****5678" {
		t.Fatalf("unexpected hint: %q", got)
	}
}
