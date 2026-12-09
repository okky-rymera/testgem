package secret

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func open(t *testing.T, passphrase, dir string) *Box {
	t.Helper()
	b, err := Open(passphrase, dir)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestSealAndUnseal(t *testing.T) {
	b := open(t, "a passphrase", "")
	for _, plain := range []string{"sk-ant-test-key-1234", "ключ › with wide characters", strings.Repeat("x", 5000)} {
		sealed, err := b.Seal(plain)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(sealed, plain) {
			t.Fatalf("the sealed text holds the plain text: %q", sealed)
		}
		got, err := b.Unseal(sealed)
		if err != nil || got != plain {
			t.Fatalf("Unseal: %q, %v; want %q", got, err, plain)
		}
	}
}

func TestEmptyStaysEmpty(t *testing.T) {
	b := open(t, "a passphrase", "")
	if s, err := b.Seal(""); s != "" || err != nil {
		t.Fatalf("Seal of an empty text: %q, %v", s, err)
	}
	if s, err := b.Unseal(""); s != "" || err != nil {
		t.Fatalf("Unseal of an empty text: %q, %v", s, err)
	}
}

// The same text sealed two times must not give the same result. If it did,
// a reader of the database could see that two secrets are equal.
func TestSealIsDifferentEachTime(t *testing.T) {
	b := open(t, "a passphrase", "")
	one, _ := b.Seal("the same text")
	two, _ := b.Seal("the same text")
	if one == two {
		t.Fatal("two seals of one text are equal")
	}
}

func TestUnsealWithTheWrongKey(t *testing.T) {
	sealed, _ := open(t, "the first passphrase", "").Seal("a secret")
	_, err := open(t, "another passphrase", "").Unseal(sealed)
	if err == nil || !strings.Contains(err.Error(), "cannot be read with this server key") {
		t.Fatalf("Unseal with another key: %v", err)
	}
	// The same passphrase in a new box reads it.
	if got, err := open(t, "the first passphrase", "").Unseal(sealed); err != nil || got != "a secret" {
		t.Fatalf("Unseal with the same passphrase: %q, %v", got, err)
	}
}

func TestUnsealDamagedText(t *testing.T) {
	b := open(t, "a passphrase", "")
	sealed, _ := b.Seal("a secret")
	raw, _ := base64.StdEncoding.DecodeString(sealed)
	raw[len(raw)-1] ^= 1 // one bit of the encrypted text changed
	for name, bad := range map[string]string{
		"not base64":  "%%% not base64 %%%",
		"too short":   base64.StdEncoding.EncodeToString([]byte("short")),
		"changed bit": base64.StdEncoding.EncodeToString(raw),
	} {
		if got, err := b.Unseal(bad); err == nil {
			t.Errorf("%s: Unseal gave %q and no error", name, got)
		}
	}
}

func TestKeyFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data") // the folder is not there yet
	first := open(t, "", dir)
	path := filepath.Join(dir, "secret.key")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("the key file was not made: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("the key file has the mode %o, want 600 (only the owner reads it)", perm)
	}
	raw, _ := os.ReadFile(path)
	if key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw))); err != nil || len(key) != 32 {
		t.Fatalf("the key file must hold 32 bytes in base64: %d bytes, %v", len(key), err)
	}

	// A second start uses the same file, so it reads the old secrets.
	sealed, _ := first.Seal("a secret")
	if got, err := open(t, "", dir).Unseal(sealed); err != nil || got != "a secret" {
		t.Fatalf("after a second start: %q, %v", got, err)
	}
	after, _ := os.ReadFile(path)
	if string(after) != string(raw) {
		t.Fatal("the second start changed the key file")
	}

	// A key file that each account of the machine can read (a copy from a
	// backup) becomes private at the next start, with the same key.
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := open(t, "", dir).Unseal(sealed); err != nil || got != "a secret" {
		t.Fatalf("after a start with an open key file: %q, %v", got, err)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Fatalf("the open key file has the mode %o after a start, want 600", info.Mode().Perm())
	}

	// The passphrase wins over the file.
	if _, err := open(t, "a passphrase", dir).Unseal(sealed); err == nil {
		t.Fatal("a box with a passphrase must not use the key file")
	}
}

func TestKeyFileNotValid(t *testing.T) {
	for name, content := range map[string]string{
		"not base64": "this is not a key",
		"too short":  base64.StdEncoding.EncodeToString([]byte("16 bytes only...")),
		"empty":      "",
	} {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "secret.key"), []byte(content), 0o600)
		if _, err := Open("", dir); err == nil || !strings.Contains(err.Error(), "not valid") {
			t.Errorf("%s: Open gave %v, want a 'not valid' error", name, err)
		}
		// A key file that is not valid must stay. A new key would make the
		// stored secrets lost for good.
		if got, _ := os.ReadFile(filepath.Join(dir, "secret.key")); string(got) != content {
			t.Errorf("%s: Open changed the key file", name)
		}
	}
}
