package crypto

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	crand "crypto/rand"

	blst "github.com/supranational/blst/bindings/go"
)

var (
	// ErrNoKey - ключ не найден
	ErrNoKey = errors.New("no BLS key found")
	// ErrDecrypt - ошибка расшифровки
	ErrDecrypt = errors.New("could not decrypt BLS key with given password")
)

// BLSKeyStore хранилище для BLS ключей
type BLSKeyStore struct {
	keyDir  string
	scryptN int
	scryptP int
	mu      sync.RWMutex
}

// BLSKeyJSON структура для хранения BLS ключа в JSON
type BLSKeyJSON struct {
	PublicKey string     `json:"publickey,omitempty"`
	Crypto    CryptoJSON `json:"crypto,omitempty"`
	Version   int        `json:"version"`
}

// NewBLSKeyStore создаёт новое хранилище для BLS ключей
func NewBLSKeyStore(keyDir string, scryptN, scryptP int) *BLSKeyStore {
	absPath, _ := filepath.Abs(keyDir)
	os.MkdirAll(absPath, 0700)

	return &BLSKeyStore{
		keyDir:  absPath,
		scryptN: scryptN,
		scryptP: scryptP,
	}
}

// GenerateKey генерирует и сохраняет новый BLS ключ
func (ks *BLSKeyStore) GenerateKey(auth string) error {
	ks.mu.Lock()
	defer ks.mu.Unlock()

	seed := make([]byte, 32)
	if _, err := crand.Read(seed); err != nil {
		return fmt.Errorf("failed to generate seed: %w", err)
	}
	privateKey := blst.KeyGen(seed)
	if privateKey == nil {
		return errors.New("failed to generate BLS key")
	}
	publicKey := new(blst.P1Affine).From(privateKey)
	if err := ks.saveKey(privateKey, publicKey, auth); err != nil {
		return err
	}
	return nil
}

// LoadKey загружает ключ по ID
func (ks *BLSKeyStore) LoadKey(keyID, auth string) (*blst.SecretKey, *blst.P1Affine, error) {
	ks.mu.Lock()
	defer ks.mu.Unlock()

	filename := filepath.Join(ks.keyDir, fmt.Sprintf("bls-%s.key", keyID))

	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, nil, ErrNoKey
	}

	var keyJSON BLSKeyJSON
	if err := json.Unmarshal(data, &keyJSON); err != nil {
		return nil, nil, fmt.Errorf("failed to parse key file: %w", err)
	}

	// Зашифрованный ключ
	if keyJSON.Crypto.Cipher != "" {
		privKeyBytes, err := DecryptBLSKey(keyJSON.Crypto, auth)
		if err != nil {
			return nil, nil, ErrDecrypt
		}
		privateKey := blst.KeyGen(privKeyBytes)
		if privateKey == nil {
			return nil, nil, errors.New("failed to restore private key")
		}
		publicKey := new(blst.P1Affine).From(privateKey)
		return privateKey, publicKey, nil
	}

	// Публичный ключ без приватного (только для тестов)
	if keyJSON.PublicKey != "" {
		pubBytes, err := hex.DecodeString(keyJSON.PublicKey)
		if err != nil {
			return nil, nil, fmt.Errorf("invalid public key hex: %w", err)
		}
		publicKey := new(blst.P1Affine).Uncompress(pubBytes)
		if publicKey == nil {
			return nil, nil, errors.New("failed to uncompress public key")
		}
		return nil, publicKey, nil
	}

	return nil, nil, errors.New("invalid key file format")
}

// saveKey сохраняет ключ в файл
func (ks *BLSKeyStore) saveKey(privateKey *blst.SecretKey, publicKey *blst.P1Affine, auth string) error {
	keyJSON := BLSKeyJSON{
		Version: 1,
	}

	// Если есть пароль - шифруем приватный ключ
	if auth != "" && privateKey != nil {
		privBytes := privateKey.Serialize()
		crypto, err := EncryptBLSKey(privBytes, auth, ks.scryptN, ks.scryptP)
		if err != nil {
			return fmt.Errorf("failed to encrypt key: %w", err)
		}
		keyJSON.Crypto = crypto
	} else if publicKey != nil {
		// Без пароля - сохраняем публичный ключ (для тестов)
		pubBytes := publicKey.Compress()
		keyJSON.PublicKey = hex.EncodeToString(pubBytes)
	}

	data, err := json.MarshalIndent(keyJSON, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal key: %w", err)
	}

	filename := filepath.Join(ks.keyDir, fmt.Sprintf("bls-%s.key", 1))
	return writeKeyFile(filename, data)
}
