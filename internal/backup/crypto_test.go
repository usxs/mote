package backup

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func setupCryptoTest(t *testing.T, chunkSize int) {
	t.Helper()
	oldChunk, oldLogN := defaultChunkSize, scryptLogN
	defaultChunkSize = chunkSize
	scryptLogN = 12
	t.Cleanup(func() {
		defaultChunkSize = oldChunk
		scryptLogN = oldLogN
	})
}

func encryptTestData(t *testing.T, data []byte, password string) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := EncryptStream(context.Background(), bytes.NewReader(data), &out, password); err != nil {
		t.Fatalf("EncryptStream: %v", err)
	}
	return out.Bytes()
}

func decryptTestData(t *testing.T, enc []byte, password string) ([]byte, error) {
	t.Helper()
	var out bytes.Buffer
	err := DecryptStream(context.Background(), bytes.NewReader(enc), &out, password)
	return out.Bytes(), err
}

func TestEncryptDecryptRoundTrip(t *testing.T) {
	setupCryptoTest(t, 64)
	cases := []struct {
		name string
		size int
	}{
		{"empty", 0},
		{"one-byte", 1},
		{"partial-chunk", 37},
		{"exact-chunk", 64},
		{"multi-chunk", 64*4 + 17},
		{"exact-multiple", 64 * 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plain := make([]byte, tc.size)
			for i := range plain {
				plain[i] = byte(i*31 + 7)
			}
			enc := encryptTestData(t, plain, "s3cret")
			if bytes.HasPrefix(enc, plain) && len(plain) > 0 {
				t.Fatal("ciphertext contains plaintext prefix")
			}
			ok, err := IsEncrypted(bytes.NewReader(enc))
			if err != nil || !ok {
				t.Fatalf("IsEncrypted = %v, %v; want true, nil", ok, err)
			}
			got, err := decryptTestData(t, enc, "s3cret")
			if err != nil {
				t.Fatalf("DecryptStream: %v", err)
			}
			if !bytes.Equal(got, plain) {
				t.Fatalf("roundtrip mismatch: got %d bytes, want %d", len(got), len(plain))
			}
		})
	}
}

func TestEncryptDecryptEmptyWrongPassword(t *testing.T) {
	setupCryptoTest(t, 64)
	enc := encryptTestData(t, nil, "right")
	if _, err := decryptTestData(t, enc, "wrong"); !errors.Is(err, ErrEncryptedWrongPassword) {
		t.Fatalf("wrong password on empty stream: got %v, want ErrEncryptedWrongPassword", err)
	}
}

func TestDecryptWrongPassword(t *testing.T) {
	setupCryptoTest(t, 64)
	enc := encryptTestData(t, bytes.Repeat([]byte("hello world"), 30), "right")
	if _, err := decryptTestData(t, enc, "wrong"); !errors.Is(err, ErrEncryptedWrongPassword) {
		t.Fatalf("wrong password: got %v, want ErrEncryptedWrongPassword", err)
	}
}

func TestDecryptTampering(t *testing.T) {
	setupCryptoTest(t, 64)
	plain := make([]byte, 64*3)
	for i := range plain {
		plain[i] = byte(i)
	}
	enc := encryptTestData(t, plain, "pw")

	t.Run("first-ciphertext", func(t *testing.T) {
		bad := append([]byte(nil), enc...)
		bad[encryptedHeaderSize+4+5] ^= 0x01
		if _, err := decryptTestData(t, bad, "pw"); !errors.Is(err, ErrEncryptedWrongPassword) {
			t.Fatalf("got %v, want ErrEncryptedWrongPassword", err)
		}
	})
	t.Run("second-ciphertext", func(t *testing.T) {
		bad := append([]byte(nil), enc...)
		secondRecord := encryptedHeaderSize + 4 + 64 + encryptedTagSize
		bad[secondRecord+4+3] ^= 0x80
		if _, err := decryptTestData(t, bad, "pw"); !errors.Is(err, ErrEncryptedCorruption) {
			t.Fatalf("got %v, want ErrEncryptedCorruption", err)
		}
	})
	t.Run("terminal-tag", func(t *testing.T) {
		bad := append([]byte(nil), enc...)
		bad[len(bad)-1] ^= 0x01
		if _, err := decryptTestData(t, bad, "pw"); !errors.Is(err, ErrEncryptedCorruption) {
			t.Fatalf("got %v, want ErrEncryptedCorruption", err)
		}
	})
	t.Run("header-salt", func(t *testing.T) {
		bad := append([]byte(nil), enc...)
		bad[12] ^= 0x01
		if _, err := decryptTestData(t, bad, "pw"); err == nil {
			t.Fatal("expected error for tampered salt")
		}
	})
	t.Run("header-version", func(t *testing.T) {
		bad := append([]byte(nil), enc...)
		bad[8] = 2
		if _, err := decryptTestData(t, bad, "pw"); !errors.Is(err, ErrEncryptedInvalidFormat) {
			t.Fatalf("got %v, want ErrEncryptedInvalidFormat", err)
		}
	})
	t.Run("header-logN", func(t *testing.T) {
		bad := append([]byte(nil), enc...)
		bad[9] = 13
		if _, err := decryptTestData(t, bad, "pw"); err == nil {
			t.Fatal("expected error for tampered logN")
		}
	})
	t.Run("record-length-too-big", func(t *testing.T) {
		bad := append([]byte(nil), enc...)
		binary.BigEndian.PutUint32(bad[encryptedHeaderSize:encryptedHeaderSize+4], 65)
		if _, err := decryptTestData(t, bad, "pw"); !errors.Is(err, ErrEncryptedInvalidFormat) {
			t.Fatalf("got %v, want ErrEncryptedInvalidFormat", err)
		}
	})
}

func TestDecryptTruncated(t *testing.T) {
	setupCryptoTest(t, 64)
	plain := bytes.Repeat([]byte("truncate me"), 20)
	enc := encryptTestData(t, plain, "pw")
	cuts := []struct {
		at   int
		want error
	}{
		{0, ErrEncryptedInvalidFormat},
		{4, ErrEncryptedInvalidFormat},
		{len(encryptedMagic), ErrEncryptedTruncated},
		{encryptedHeaderSize - 1, ErrEncryptedTruncated},
		{encryptedHeaderSize, ErrEncryptedTruncated},
		{encryptedHeaderSize + 2, ErrEncryptedTruncated},
		{encryptedHeaderSize + 4 + 64, ErrEncryptedTruncated},
		{len(enc) - 1, ErrEncryptedTruncated},
	}
	for _, tc := range cuts {
		if tc.at > len(enc) {
			continue
		}
		if _, err := decryptTestData(t, enc[:tc.at], "pw"); !errors.Is(err, tc.want) {
			t.Errorf("cut at %d: got %v, want %v", tc.at, err, tc.want)
		}
	}
}

func TestDecryptTrailingBytes(t *testing.T) {
	setupCryptoTest(t, 64)
	enc := encryptTestData(t, []byte("payload"), "pw")
	bad := append(append([]byte(nil), enc...), 0x00)
	if _, err := decryptTestData(t, bad, "pw"); !errors.Is(err, ErrEncryptedInvalidFormat) {
		t.Fatalf("trailing single byte: got %v, want ErrEncryptedInvalidFormat", err)
	}
	bad = append(append([]byte(nil), enc...), []byte("extra record")...)
	if _, err := decryptTestData(t, bad, "pw"); !errors.Is(err, ErrEncryptedInvalidFormat) {
		t.Fatalf("trailing data: got %v, want ErrEncryptedInvalidFormat", err)
	}
}

func TestDecryptGarbage(t *testing.T) {
	if _, err := decryptTestData(t, nil, "pw"); !errors.Is(err, ErrEncryptedInvalidFormat) {
		t.Fatalf("empty input: got %v, want ErrEncryptedInvalidFormat", err)
	}
	if _, err := decryptTestData(t, []byte("not an encrypted backup at all, definitely long enough"), "pw"); !errors.Is(err, ErrEncryptedInvalidFormat) {
		t.Fatalf("garbage: got %v, want ErrEncryptedInvalidFormat", err)
	}
}

func TestParseEncryptedHeaderBounds(t *testing.T) {
	h, err := buildEncryptedHeader(15, 8, 1, 1<<20)
	if err != nil {
		t.Fatalf("buildEncryptedHeader: %v", err)
	}
	base := h.raw
	cases := []struct {
		name string
		mod  func(b []byte)
		ok   bool
	}{
		{"valid", func(b []byte) {}, true},
		{"logN-too-low", func(b []byte) { b[9] = 9 }, false},
		{"logN-too-high", func(b []byte) { b[9] = 21 }, false},
		{"r-zero", func(b []byte) { b[10] = 0 }, false},
		{"r-too-high", func(b []byte) { b[10] = 17 }, false},
		{"p-zero", func(b []byte) { b[11] = 0 }, false},
		{"p-too-high", func(b []byte) { b[11] = 5 }, false},
		{"memory-absurd", func(b []byte) { b[9] = 20; b[10] = 16 }, false},
		{"memory-boundary-ok", func(b []byte) { b[9] = 20; b[10] = 8 }, true},
		{"chunk-zero", func(b []byte) { binary.BigEndian.PutUint32(b[28:32], 0) }, false},
		{"chunk-too-big", func(b []byte) { binary.BigEndian.PutUint32(b[28:32], encryptedMaxChunkSize+1) }, false},
		{"bad-magic", func(b []byte) { b[0] = 'X' }, false},
		{"bad-version", func(b []byte) { b[8] = 0 }, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := append([]byte(nil), base[:]...)
			tc.mod(raw)
			_, err := parseEncryptedHeader(raw)
			if tc.ok && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !tc.ok && !errors.Is(err, ErrEncryptedInvalidFormat) {
				t.Fatalf("got %v, want ErrEncryptedInvalidFormat", err)
			}
		})
	}
}

func TestEncryptFileDecryptFile(t *testing.T) {
	setupCryptoTest(t, 128)
	dir := t.TempDir()
	src := filepath.Join(dir, "source.bin")
	plain := bytes.Repeat([]byte("file payload 0123456789"), 50)
	if err := os.WriteFile(src, plain, 0o600); err != nil {
		t.Fatal(err)
	}
	encPath := filepath.Join(dir, "backup.enc")
	if err := EncryptFile(context.Background(), src, encPath, "pw"); err != nil {
		t.Fatalf("EncryptFile: %v", err)
	}
	info, err := os.Stat(encPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("encrypted file mode = %o, want 600", got)
	}
	ok, err := IsEncryptedFile(encPath)
	if err != nil || !ok {
		t.Fatalf("IsEncryptedFile(enc) = %v, %v; want true, nil", ok, err)
	}
	ok, err = IsEncryptedFile(src)
	if err != nil || ok {
		t.Fatalf("IsEncryptedFile(src) = %v, %v; want false, nil", ok, err)
	}

	outPath := filepath.Join(dir, "restored.bin")
	if err := DecryptFile(context.Background(), encPath, outPath, "pw"); err != nil {
		t.Fatalf("DecryptFile: %v", err)
	}
	got, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatal("file roundtrip mismatch")
	}
	info, err = os.Stat(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("decrypted file mode = %o, want 600", got)
	}

	if err := DecryptFile(context.Background(), encPath, filepath.Join(dir, "bad.bin"), "wrong"); !errors.Is(err, ErrEncryptedWrongPassword) {
		t.Fatalf("DecryptFile wrong password: got %v, want ErrEncryptedWrongPassword", err)
	}
}

func TestIsEncryptedFileMissingAndShort(t *testing.T) {
	dir := t.TempDir()
	if _, err := IsEncryptedFile(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("expected error for missing file")
	}
	empty := filepath.Join(dir, "empty")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	ok, err := IsEncryptedFile(empty)
	if err != nil || ok {
		t.Fatalf("empty file: got %v, %v; want false, nil", ok, err)
	}
	partial := filepath.Join(dir, "partial")
	if err := os.WriteFile(partial, []byte("MOTE"), 0o600); err != nil {
		t.Fatal(err)
	}
	ok, err = IsEncryptedFile(partial)
	if err != nil || ok {
		t.Fatalf("short file: got %v, %v; want false, nil", ok, err)
	}
}

func TestEncryptedContextCancellation(t *testing.T) {
	setupCryptoTest(t, 64)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var buf bytes.Buffer
	if err := EncryptStream(ctx, bytes.NewReader([]byte("data")), &buf, "pw"); !errors.Is(err, context.Canceled) {
		t.Fatalf("EncryptStream cancelled: got %v, want context.Canceled", err)
	}
	enc := encryptTestData(t, bytes.Repeat([]byte("abc"), 100), "pw")
	if err := DecryptStream(ctx, bytes.NewReader(enc), &buf, "pw"); !errors.Is(err, context.Canceled) {
		t.Fatalf("DecryptStream cancelled: got %v, want context.Canceled", err)
	}
	// Cancel mid-stream: cancel after the first chunk is read.
	midCtx, midCancel := context.WithCancel(context.Background())
	r := &cancelAfterReader{r: bytes.NewReader(bytes.Repeat([]byte("x"), 64*4)), cancel: midCancel}
	err := EncryptStream(midCtx, r, io.Discard, "pw")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("EncryptStream mid-stream cancel: got %v, want context.Canceled", err)
	}
}

type cancelAfterReader struct {
	r      io.Reader
	cancel context.CancelFunc
	done   bool
}

func (c *cancelAfterReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if n > 0 && !c.done {
		c.done = true
		c.cancel()
	}
	return n, err
}
