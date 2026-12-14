package secure

import "testing"

func TestEncryptionRequiresConfiguredKey(t *testing.T) {
	if _, err := EncryptString("sample"); err == nil {
		t.Fatal("missing key must not silently use a shared passphrase")
	}
	SetSecretKey("test-only-key")
	encrypted, err := EncryptString("sample")
	if err != nil {
		t.Fatal(err)
	}
	if value, err := DecryptString(encrypted); err != nil || value != "sample" {
		t.Fatal("explicit key should round trip")
	}
	SetSecretKey(" ")
	if _, err := DecryptString(encrypted); err == nil {
		t.Fatal("clearing the key must disable decryption")
	}
}
