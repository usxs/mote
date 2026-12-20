package backup

import (
	"bufio"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"

	"golang.org/x/crypto/scrypt"
)

// Encrypted backup stream format (version 1):
//
//	header (32 bytes):
//	  magic "MOTEENC1" (8)
//	  version = 1 (1)
//	  scrypt logN (1), r (1), p (1)
//	  salt (16)
//	  chunk plaintext size, big-endian uint32 (4)
//	records, repeated:
//	  4-byte big-endian plaintext length
//	  AES-256-GCM ciphertext + 16-byte tag (nonce derived from record index)
//	terminal record:
//	  length 0, authenticated empty plaintext
//
// Every record is authenticated with AAD = header || record index (8 BE) ||
// plaintext length (4 BE). The nonce is 4 zero bytes followed by the 8-byte
// big-endian record index. The terminal record is followed by clean EOF.

const (
	encryptedMagic   = "MOTEENC1"
	encryptedVersion = 1

	encryptedHeaderSize = 8 + 1 + 1 + 1 + 1 + 16 + 4
	encryptedSaltSize   = 16
	encryptedKeySize    = 32
	encryptedNonceSize  = 12
	encryptedTagSize    = 16

	encryptedMinLogN = 10
	encryptedMaxLogN = 20
	encryptedMaxR    = 16
	encryptedMaxP    = 4
	// encryptedMaxScryptMemory caps the scrypt working set (128*N*r bytes).
	encryptedMaxScryptMemory = 1 << 30

	encryptedMinChunkSize = 1
	encryptedMaxChunkSize = 16 << 20
)

// Package-level hooks, overridden in tests to keep them fast/small.
var (
	defaultChunkSize = 1 << 20
	scryptLogN       = 15
	scryptR          = 8
	scryptP          = 1
)

var (
	// ErrEncryptedWrongPassword is returned when the password is wrong or
	// authentication of the first record fails (which is indistinguishable
	// from a wrong password, e.g. a modified header or salt).
	ErrEncryptedWrongPassword = errors.New("encrypted backup: wrong password or authentication failed")
	// ErrEncryptedTruncated is returned when the stream ends before the
	// authenticated terminal record.
	ErrEncryptedTruncated = errors.New("encrypted backup: stream truncated")
	// ErrEncryptedInvalidFormat is returned for malformed headers, invalid
	// parameters, oversized records or trailing bytes after the terminal record.
	ErrEncryptedInvalidFormat = errors.New("encrypted backup: invalid format")
	// ErrEncryptedCorruption is returned when authentication of a record after
	// the first one fails.
	ErrEncryptedCorruption = errors.New("encrypted backup: data corrupted")
)

// IsEncryptedFile reports whether the file at path starts with the encrypted
// backup magic bytes.
func IsEncryptedFile(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	return isEncrypted(f)
}

// IsEncrypted reports whether r starts with the encrypted backup magic bytes.
// It may read ahead into a buffered reader, so callers that need to consume r
// afterwards should wrap it in a bufio.Reader before calling IsEncrypted.
func IsEncrypted(r io.Reader) (bool, error) {
	return isEncrypted(r)
}

func isEncrypted(r io.Reader) (bool, error) {
	br, ok := r.(*bufio.Reader)
	if !ok {
		br = bufio.NewReaderSize(r, len(encryptedMagic))
	}
	magic, err := br.Peek(len(encryptedMagic))
	if err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, bufio.ErrBufferFull) {
			return false, nil
		}
		return false, err
	}
	return string(magic) == encryptedMagic, nil
}

type encryptedHeader struct {
	version   byte
	logN      int
	r         int
	p         int
	salt      [encryptedSaltSize]byte
	chunkSize uint32
	raw       [encryptedHeaderSize]byte
}

func buildEncryptedHeader(logN, r, p int, chunkSize int) (*encryptedHeader, error) {
	if err := validateScryptParams(logN, r, p); err != nil {
		return nil, err
	}
	if chunkSize < encryptedMinChunkSize || chunkSize > encryptedMaxChunkSize {
		return nil, fmt.Errorf("%w: chunk size %d out of range", ErrEncryptedInvalidFormat, chunkSize)
	}
	h := &encryptedHeader{
		version:   encryptedVersion,
		logN:      logN,
		r:         r,
		p:         p,
		chunkSize: uint32(chunkSize),
	}
	if _, err := rand.Read(h.salt[:]); err != nil {
		return nil, fmt.Errorf("encrypted backup: generate salt: %w", err)
	}
	copy(h.raw[0:8], encryptedMagic)
	h.raw[8] = h.version
	h.raw[9] = byte(logN)
	h.raw[10] = byte(r)
	h.raw[11] = byte(p)
	copy(h.raw[12:28], h.salt[:])
	binary.BigEndian.PutUint32(h.raw[28:32], h.chunkSize)
	return h, nil
}

func parseEncryptedHeader(raw []byte) (*encryptedHeader, error) {
	if len(raw) != encryptedHeaderSize {
		return nil, fmt.Errorf("%w: short header", ErrEncryptedInvalidFormat)
	}
	if string(raw[0:8]) != encryptedMagic {
		return nil, fmt.Errorf("%w: bad magic", ErrEncryptedInvalidFormat)
	}
	h := &encryptedHeader{
		version:   raw[8],
		logN:      int(raw[9]),
		r:         int(raw[10]),
		p:         int(raw[11]),
		chunkSize: binary.BigEndian.Uint32(raw[28:32]),
	}
	copy(h.raw[:], raw)
	copy(h.salt[:], raw[12:28])
	if h.version != encryptedVersion {
		return nil, fmt.Errorf("%w: unsupported version %d", ErrEncryptedInvalidFormat, h.version)
	}
	if err := validateScryptParams(h.logN, h.r, h.p); err != nil {
		return nil, err
	}
	if h.chunkSize < encryptedMinChunkSize || h.chunkSize > encryptedMaxChunkSize {
		return nil, fmt.Errorf("%w: chunk size %d out of range", ErrEncryptedInvalidFormat, h.chunkSize)
	}
	return h, nil
}

func validateScryptParams(logN, r, p int) error {
	if logN < encryptedMinLogN || logN > encryptedMaxLogN {
		return fmt.Errorf("%w: scrypt logN %d out of range", ErrEncryptedInvalidFormat, logN)
	}
	if r < 1 || r > encryptedMaxR {
		return fmt.Errorf("%w: scrypt r %d out of range", ErrEncryptedInvalidFormat, r)
	}
	if p < 1 || p > encryptedMaxP {
		return fmt.Errorf("%w: scrypt p %d out of range", ErrEncryptedInvalidFormat, p)
	}
	// 128 * N * r bytes of memory; reject absurd values before deriving.
	mem := (int64(128) << uint(logN)) * int64(r)
	if mem > encryptedMaxScryptMemory {
		return fmt.Errorf("%w: scrypt memory %d exceeds limit", ErrEncryptedInvalidFormat, mem)
	}
	return nil
}

func (h *encryptedHeader) deriveKey(password string) ([]byte, error) {
	key, err := scrypt.Key([]byte(password), h.salt[:], 1<<uint(h.logN), h.r, h.p, encryptedKeySize)
	if err != nil {
		return nil, fmt.Errorf("%w: derive key: %v", ErrEncryptedInvalidFormat, err)
	}
	return key, nil
}

func encryptedNonce(index uint64) [encryptedNonceSize]byte {
	var nonce [encryptedNonceSize]byte
	binary.BigEndian.PutUint64(nonce[4:], index)
	return nonce
}

func encryptedAAD(h *encryptedHeader, index uint64, length uint32) [encryptedHeaderSize + 8 + 4]byte {
	var aad [encryptedHeaderSize + 8 + 4]byte
	copy(aad[:], h.raw[:])
	binary.BigEndian.PutUint64(aad[encryptedHeaderSize:], index)
	binary.BigEndian.PutUint32(aad[encryptedHeaderSize+8:], length)
	return aad
}

func newAEAD(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func writeAll(w io.Writer, buf []byte) error {
	for len(buf) > 0 {
		n, err := w.Write(buf)
		if err != nil {
			return err
		}
		if n <= 0 {
			return io.ErrShortWrite
		}
		buf = buf[n:]
	}
	return nil
}

func writeEncryptedRecord(ctx context.Context, dst io.Writer, aead cipher.AEAD, h *encryptedHeader, index uint64, plaintext []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	length := uint32(len(plaintext))
	buf := make([]byte, 4+len(plaintext)+encryptedTagSize)
	binary.BigEndian.PutUint32(buf[:4], length)
	nonce := encryptedNonce(index)
	aad := encryptedAAD(h, index, length)
	aead.Seal(buf[4:4], nonce[:], plaintext, aad[:])
	return writeAll(dst, buf)
}

// EncryptStream encrypts src into dst using password with the Mote encrypted
// backup format. Context cancellation is checked between chunks.
func EncryptStream(ctx context.Context, src io.Reader, dst io.Writer, password string) error {
	logN, r, p := scryptLogN, scryptR, scryptP
	h, err := buildEncryptedHeader(logN, r, p, defaultChunkSize)
	if err != nil {
		return err
	}
	key, err := h.deriveKey(password)
	if err != nil {
		return err
	}
	defer clear(key)
	aead, err := newAEAD(key)
	if err != nil {
		return fmt.Errorf("encrypted backup: init cipher: %w", err)
	}
	if err := writeAll(dst, h.raw[:]); err != nil {
		return err
	}
	buf := make([]byte, int(h.chunkSize))
	var index uint64
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := io.ReadFull(src, buf)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return writeEncryptedRecord(ctx, dst, aead, h, index, nil)
			}
			if errors.Is(err, io.ErrUnexpectedEOF) {
				if werr := writeEncryptedRecord(ctx, dst, aead, h, index, buf[:n]); werr != nil {
					return werr
				}
				index++
				return writeEncryptedRecord(ctx, dst, aead, h, index, nil)
			}
			return err
		}
		if err := writeEncryptedRecord(ctx, dst, aead, h, index, buf[:n]); err != nil {
			return err
		}
		index++
	}
}

// DecryptStream decrypts src into dst using password. It authenticates every
// record including the empty terminal record and rejects trailing bytes.
func DecryptStream(ctx context.Context, src io.Reader, dst io.Writer, password string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	rawHeader := make([]byte, encryptedHeaderSize)
	n, err := io.ReadFull(src, rawHeader)
	if err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			if n >= len(encryptedMagic) && string(rawHeader[:len(encryptedMagic)]) == encryptedMagic {
				return fmt.Errorf("%w: incomplete header", ErrEncryptedTruncated)
			}
			return fmt.Errorf("%w: missing header", ErrEncryptedInvalidFormat)
		}
		return err
	}
	h, err := parseEncryptedHeader(rawHeader)
	if err != nil {
		return err
	}
	key, err := h.deriveKey(password)
	if err != nil {
		return err
	}
	defer clear(key)
	aead, err := newAEAD(key)
	if err != nil {
		return fmt.Errorf("encrypted backup: init cipher: %w", err)
	}

	buf := make([]byte, int(h.chunkSize)+encryptedTagSize)
	var index uint64
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		var lenBuf [4]byte
		if _, err := io.ReadFull(src, lenBuf[:]); err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				return fmt.Errorf("%w: missing record at index %d", ErrEncryptedTruncated, index)
			}
			return err
		}
		length := binary.BigEndian.Uint32(lenBuf[:])
		if length > h.chunkSize {
			return fmt.Errorf("%w: record length %d exceeds chunk size %d", ErrEncryptedInvalidFormat, length, h.chunkSize)
		}
		recordSize := int(length) + encryptedTagSize
		record := buf[:recordSize]
		if _, err := io.ReadFull(src, record); err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				return fmt.Errorf("%w: incomplete record at index %d", ErrEncryptedTruncated, index)
			}
			return err
		}
		nonce := encryptedNonce(index)
		aad := encryptedAAD(h, index, length)
		plaintext, err := aead.Open(record[:0], nonce[:], record, aad[:])
		if err != nil {
			if index == 0 {
				return fmt.Errorf("%w: record 0 authentication failed", ErrEncryptedWrongPassword)
			}
			return fmt.Errorf("%w: record %d authentication failed", ErrEncryptedCorruption, index)
		}
		if length == 0 {
			// Terminal record authenticated; the stream must end here.
			var extra [1]byte
			if _, err := io.ReadFull(src, extra[:]); err != nil {
				if errors.Is(err, io.EOF) {
					return nil
				}
				return err
			}
			return fmt.Errorf("%w: trailing data after terminal record", ErrEncryptedInvalidFormat)
		}
		if err := writeAll(dst, plaintext); err != nil {
			return err
		}
		index++
	}
}

// EncryptFile encrypts srcPath into dstPath with mode 0600. dstPath is created
// or truncated; on failure the caller is responsible for removing it.
func EncryptFile(ctx context.Context, srcPath, dstPath, password string) error {
	return transformEncryptedFile(ctx, srcPath, dstPath, password, true)
}

// DecryptFile decrypts srcPath into dstPath with mode 0600. dstPath is created
// or truncated; on failure the caller is responsible for removing it.
func DecryptFile(ctx context.Context, srcPath, dstPath, password string) error {
	return transformEncryptedFile(ctx, srcPath, dstPath, password, false)
}

func transformEncryptedFile(ctx context.Context, srcPath, dstPath, password string, encrypt bool) error {
	src, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(dstPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	var streamErr error
	if encrypt {
		streamErr = EncryptStream(ctx, src, dst, password)
	} else {
		streamErr = DecryptStream(ctx, src, dst, password)
	}
	closeErr := dst.Close()
	if streamErr != nil {
		return streamErr
	}
	return closeErr
}
