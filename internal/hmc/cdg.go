package hmc

import (
	"encoding/hex"
	"fmt"
	"os"
)

// cdgKey returns the XOR key used for CDG encryption/decryption in HMC files.
// The key is read from the MUSUBI_CDG_KEY environment variable (hex-encoded)
// and is not distributed with the source. Users must supply their own.
func cdgKey() ([]byte, error) {
	s := os.Getenv("MUSUBI_CDG_KEY")
	if s == "" {
		return nil, fmt.Errorf("MUSUBI_CDG_KEY is not set; see README for configuration")
	}
	k, err := hex.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("MUSUBI_CDG_KEY is not valid hex: %w", err)
	}
	if len(k) == 0 {
		return nil, fmt.Errorf("MUSUBI_CDG_KEY decodes to zero bytes")
	}
	return k, nil
}

// EncryptCDG encrypts plain CDG data using the configured XOR key.
func EncryptCDG(plain []byte) ([]byte, error) {
	return xorCDG(plain)
}

// DecryptCDG decrypts encrypted CDG data using the configured XOR key.
// XOR is symmetric, so this is the same operation as EncryptCDG.
func DecryptCDG(encrypted []byte) ([]byte, error) {
	return xorCDG(encrypted)
}

// xorCDG applies the repeating XOR key to the input data.
func xorCDG(data []byte) ([]byte, error) {
	key, err := cdgKey()
	if err != nil {
		return nil, err
	}
	result := make([]byte, len(data))
	for i, b := range data {
		result[i] = b ^ key[i%len(key)]
	}
	return result, nil
}
