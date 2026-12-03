package secure

import (
	"errors"
	"testing"
)

func TestEncryptDecryptRoundTrip(t *testing.T) {
	payload, err := Encrypt("只有口令才能看到的内容", "correct horse")
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	got, err := Decrypt(payload, "correct horse")
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if got != "只有口令才能看到的内容" {
		t.Fatalf("plaintext = %q", got)
	}

	if _, err := Decrypt(payload, "wrong"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("wrong password error = %v", err)
	}
	if _, err := Decrypt(payload, ""); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("empty password error = %v", err)
	}
}

func TestEncryptUsesFreshSaltAndNonce(t *testing.T) {
	first, err := Encrypt("same", "password")
	if err != nil {
		t.Fatal(err)
	}
	second, err := Encrypt("same", "password")
	if err != nil {
		t.Fatal(err)
	}
	if first.Salt == second.Salt || first.IV == second.IV || first.Data == second.Data {
		t.Fatalf("encryptions should differ: %#v %#v", first, second)
	}
}
