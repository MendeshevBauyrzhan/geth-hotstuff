package crypto

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	blst "github.com/supranational/blst/bindings/go"
)

// keyStore is the key storage interface
type keyStore interface {
	// GetKey decrypts and returns the key.
	GetKey(filename string, auth string) (*SecretKey, error)
	// StoreKey encrypts and writes the key.
	StoreKey(filename string, k *SecretKey, auth string) error
	// JoinPath builds the absolute path to the key store.
	JoinPath(filename string) string
}

// plainKeyJSON is the JSON object for writing a key to storage
type plainKeyJSON struct {
	PrivateKey string `json:"privatekey"`
}

// encryptedKeyJSON is the JSON object obtained when reading an encrypted key from storage
type encryptedKeyJSON struct {
	Crypto CryptoJSON `json:"crypto"`
}

type cipherparamsJSON struct {
	IV string `json:"iv"`
}

func (k *SecretKey) MarshalJSON() (j []byte, err error) {
	compressedKey, err := k.Compress()
	if err != nil {
		return nil, err
	}
	jStruct := plainKeyJSON{string(compressedKey)}
	j, err = json.Marshal(jStruct)
	return j, err
}

func (k *SecretKey) UnmarshalJSON(j []byte) (err error) {
	keyJSON := new(plainKeyJSON)
	err = json.Unmarshal(j, &keyJSON)
	if err != nil {
		return err
	}

	// restore secret key from string
	sk, err := DeriveSecretKeyFromString(keyJSON.PrivateKey)
	if err != nil {
		return err
	}
	k.Sk = sk.Sk

	return nil
}

// newKey generates a new secret key
func newKey(rand io.Reader) (*SecretKey, error) {
	seed := make([]byte, 32)
	if _, err := io.ReadFull(rand, seed); err != nil {
		return nil, err
	}
	return &SecretKey{blst.KeyGen(seed)}, nil
}

// storeNewKey saves the key to the key store
func storeNewKey(ks keyStore, rand io.Reader, auth string) (*SecretKey, error) {
	key, err := newKey(rand)
	if err != nil {
		return nil, err
	}
	dir := ks.JoinPath("blskey_must_be_unique")
	if err = ks.StoreKey(dir, key, auth); err != nil {
		return nil, err
	}
	return key, err
}

// writeKeyFile atomically writes a key file to the specified directory.
func writeKeyFile(file string, content []byte) error {
	// create a temporary file
	tmp, err := os.CreateTemp(filepath.Dir(file), "tmp-"+filepath.Base(file))
	if err != nil {
		return fmt.Errorf("failed to create temp file: %w", err)
	}
	tmpName := tmp.Name()

	// guaranteed closure and deletion of the file
	defer func() {
		tmp.Close()
		if err != nil {
			os.Remove(tmpName)
		}
	}()

	// write data to the temporary file
	if _, err = tmp.Write(content); err != nil {
		return fmt.Errorf("failed to write temp file: %w", err)
	}

	// write the temporary file to disk
	if err = tmp.Sync(); err != nil {
		return fmt.Errorf("failed to sync temp file: %w", err)
	}

	// close the file
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("failed to close temp file: %w", err)
	}

	// rename the file
	if err = os.Rename(tmpName, file); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("failed to rename temp file: %w", err)
	}

	return nil
}
