package secretbox

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"testing"
)

var key = bytes.Repeat([]byte{7}, 32)

func TestSealOpenRoundTrip(t *testing.T) {
	for _, k := range []string{base64.StdEncoding.EncodeToString(key), hex.EncodeToString(key)} {
		b, err := New(k)
		if err != nil {
			t.Fatal(err)
		}
		sealed, err := b.Seal("wx-secret-123")
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(sealed, []byte("wx-secret-123")) {
			t.Fatal("ciphertext contains the plaintext")
		}
		got, err := b.Open(sealed)
		if err != nil || got != "wx-secret-123" {
			t.Fatalf("Open = %q, %v", got, err)
		}
		again, _ := b.Seal("wx-secret-123")
		if bytes.Equal(sealed, again) {
			t.Fatal("two seals of the same secret are identical (nonce reuse)")
		}
	}
}

func TestWrongKeyAndTampering(t *testing.T) {
	a, _ := New(base64.StdEncoding.EncodeToString(key))
	other, _ := New(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{8}, 32)))
	sealed, _ := a.Seal("s")
	if _, err := other.Open(sealed); err == nil {
		t.Fatal("opened with the wrong key")
	}
	sealed[len(sealed)-1] ^= 1
	if _, err := a.Open(sealed); err == nil {
		t.Fatal("opened a tampered ciphertext")
	}
	if _, err := a.Open([]byte{1}); err == nil {
		t.Fatal("opened a too-short ciphertext")
	}
}

func TestNoKeyAndBadKey(t *testing.T) {
	b, err := New("")
	if err != nil || b.HasKey() {
		t.Fatalf("empty key: %v %v", b, err)
	}
	if _, err := b.Seal("x"); !errors.Is(err, ErrNoKey) {
		t.Fatalf("Seal without key: %v", err)
	}
	if _, err := New("too-short"); err == nil {
		t.Fatal("accepted a short key")
	}
}
