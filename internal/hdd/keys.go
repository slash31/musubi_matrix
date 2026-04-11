package hdd

import (
	"fmt"
	"os"
)

// DBKey returns the SQLCipher key for the factory song database.
// The key is read from the MUSUBI_DB_KEY environment variable and is not
// distributed with the source. Users must supply their own.
func DBKey() (string, error) {
	k := os.Getenv("MUSUBI_DB_KEY")
	if k == "" {
		return "", fmt.Errorf("MUSUBI_DB_KEY is not set; see README for configuration")
	}
	return k, nil
}
