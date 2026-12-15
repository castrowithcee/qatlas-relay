package handshake

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/binary"
	"errors"
)

const (
	secretSize = 32
	// recordsPerKey is the number of records after which both sides move to the next key on their own. It
	// stays far below the limit of AES-GCM for one key.
	recordsPerKey = 1 << 20
	// Overhead is what encryption adds to a record.
	Overhead = 16
)

// ErrDecrypt reports a record that was changed, repeated, dropped or reordered on the way.
var ErrDecrypt = errors.New("record can not be decrypted")

// Cipher encrypts or decrypts the records of one direction, in order. It is not safe for concurrent use.
type Cipher struct {
	secret  []byte
	aead    cipher.AEAD
	iv      [12]byte
	counter uint64
	broken  bool
}

func newCipher(secret []byte) (*Cipher, error) {
	c := &Cipher{}
	return c, c.rekey(secret)
}

func (c *Cipher) rekey(secret []byte) error {
	key, err := hkdf.Expand(sha256.New, secret, "key", 32)
	if err != nil {
		return err
	}
	iv, err := hkdf.Expand(sha256.New, secret, "iv", len(c.iv))
	if err != nil {
		return err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	c.aead, err = cipher.NewGCM(block)
	c.secret, c.counter = secret, 0
	copy(c.iv[:], iv)
	return err
}

// next returns the nonce of the next record.
func (c *Cipher) next() ([]byte, error) {
	if c.counter == recordsPerKey {
		secret, err := hkdf.Expand(sha256.New, c.secret, "next", secretSize)
		if err == nil {
			err = c.rekey(secret)
		}
		if err != nil {
			return nil, err
		}
	}
	nonce := c.iv
	binary.BigEndian.PutUint64(nonce[4:], binary.BigEndian.Uint64(nonce[4:])^c.counter)
	c.counter++
	return nonce[:], nil
}

// Seal appends the encrypted record to dst.
func (c *Cipher) Seal(dst, plain []byte) ([]byte, error) {
	nonce, err := c.next()
	if err != nil {
		return nil, err
	}
	return c.aead.Seal(dst, nonce, plain, nil), nil
}

// Open appends the decrypted record to dst. After the first failure every further call fails.
func (c *Cipher) Open(dst, record []byte) ([]byte, error) {
	if c.broken {
		return nil, ErrDecrypt
	}
	nonce, err := c.next()
	if err != nil {
		return nil, err
	}
	out, err := c.aead.Open(dst, nonce, record, nil)
	if err != nil {
		c.broken = true
		return nil, ErrDecrypt
	}
	return out, nil
}
