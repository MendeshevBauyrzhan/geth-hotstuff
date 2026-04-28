package crypto

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"

	"github.com/ethereum/go-ethereum/crypto"
	"golang.org/x/crypto/scrypt"
)

const (
	// StandardScryptN - standard N parameter for Scrypt algorithm (high security)
	StandardScryptN = 1 << 18

	// StandardScryptP - standard P parameter for Scrypt algorithm
	StandardScryptP = 1

	// LightScryptN - lightweight N parameter for testing (fewer resources)
	LightScryptN = 1 << 12

	// LightScryptP - lightweight P parameter for testing
	LightScryptP = 6

	// scryptR - R parameter for Scrypt (fixed value 8)
	scryptR = 8
	// scryptDKLen - derived key length in bytes
	scryptDKLen = 32
	// keyHeaderKDF - identifier of the KDF function used
	keyHeaderKDF = "scrypt"
)

// CryptoJSON represents the structure of an encrypted key in JSON format
type CryptoJSON struct {
	Cipher       string                 `json:"cipher"`       // Name of the encryption algorithm
	CipherText   string                 `json:"ciphertext"`   // Encrypted data in hex format
	CipherParams CipherParamsJSON       `json:"cipherparams"` // Encryption parameters
	KDF          string                 `json:"kdf"`          // Key Derivation Function (KDF)
	KDFParams    map[string]interface{} `json:"kdfparams"`    // KDF parameters
	MAC          string                 `json:"mac"`          // Message Authentication Code
}

// CipherParamsJSON contains parameters for the encryption algorithm
type CipherParamsJSON struct {
	IV string `json:"iv"` // Initialization Vector (IV) in hex format
}

// EncryptBLSKey encrypts a BLS private key using a password
func EncryptBLSKey(privKey []byte, auth string, scryptN, scryptP int) (CryptoJSON, error) {
	// Generate a random salt for KDF
	// Salt prevents rainbow table attacks
	salt := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return CryptoJSON{}, err
	}

	// Apply scrypt to derive a key from the password and salt
	// scrypt is a slow function resistant to hardware attacks
	derivedKey, err := scrypt.Key([]byte(auth), salt, scryptN, scryptR, scryptP, scryptDKLen)
	if err != nil {
		return CryptoJSON{}, err
	}
	// First 16 bytes are used as the encryption key
	encryptKey := derivedKey[:16]

	// Generate a random initialization vector (IV)
	// IV must be unique for each encryption
	iv := make([]byte, aes.BlockSize)
	if _, err := io.ReadFull(rand.Reader, iv); err != nil {
		return CryptoJSON{}, err
	}

	// Encrypt the private key using AES in CTR mode
	// CTR mode turns a block cipher into a stream cipher
	cipherText, err := aesCTRXOR(encryptKey, privKey, iv)
	if err != nil {
		return CryptoJSON{}, err
	}

	// Compute MAC (Message Authentication Code)
	// MAC protects against modification of encrypted data
	// Uses the last 16 bytes of the derived key
	mac := crypto.Keccak256(derivedKey[16:32], cipherText)

	// Prepare scrypt parameters for storage
	// These parameters will be needed for decryption
	scryptParams := map[string]interface{}{
		"n":     scryptN,
		"r":     scryptR,
		"p":     scryptP,
		"dklen": scryptDKLen,
		"salt":  hex.EncodeToString(salt),
	}

	// Encryption parameters contain the IV
	cipherParams := CipherParamsJSON{
		IV: hex.EncodeToString(iv),
	}

	// Return the complete structure with encrypted data
	return CryptoJSON{
		Cipher:       "aes-128-ctr",
		CipherText:   hex.EncodeToString(cipherText),
		CipherParams: cipherParams,
		KDF:          keyHeaderKDF,
		KDFParams:    scryptParams,
		MAC:          hex.EncodeToString(mac),
	}, nil
}

// DecryptBLSKey decrypts a BLS private key from the CryptoJSON structure
func DecryptBLSKey(cryptoJSON CryptoJSON, auth string) ([]byte, error) {
	// Check that a supported encryption algorithm is used
	if cryptoJSON.Cipher != "aes-128-ctr" {
		return nil, fmt.Errorf("unsupported encryption algorithm: %s", cryptoJSON.Cipher)
	}

	// Decode all hex fields into byte arrays
	// MAC - authentication code
	mac, err := hex.DecodeString(cryptoJSON.MAC)
	if err != nil {
		return nil, fmt.Errorf("invalid MAC: %w", err)
	}

	// IV - initialization vector
	iv, err := hex.DecodeString(cryptoJSON.CipherParams.IV)
	if err != nil {
		return nil, fmt.Errorf("invalid IV: %w", err)
	}

	// Ciphertext
	cipherText, err := hex.DecodeString(cryptoJSON.CipherText)
	if err != nil {
		return nil, fmt.Errorf("invalid ciphertext: %w", err)
	}

	// Derive the key from the password using the stored scrypt parameters
	derivedKey, err := getScryptKey(cryptoJSON, auth)
	if err != nil {
		return nil, err
	}

	// Verify MAC for authentication
	// MAC must match - this guarantees the password is correct and data is not corrupted
	calculatedMAC := crypto.Keccak256(derivedKey[16:32], cipherText)
	if !bytes.Equal(calculatedMAC, mac) {
		return nil, errors.New("failed to decrypt key: invalid password")
	}

	// Decrypt the data
	// Use the first 16 bytes of the derived key as the encryption key
	plainText, err := aesCTRXOR(derivedKey[:16], cipherText, iv)
	if err != nil {
		return nil, err
	}

	return plainText, nil
}

// getScryptKey extracts scrypt parameters from CryptoJSON and derives the key
// Helper function for DecryptBLSKey
func getScryptKey(cryptoJSON CryptoJSON, auth string) ([]byte, error) {
	// Get the parameter map
	params := cryptoJSON.KDFParams

	// Decode salt from hex
	salt, err := hex.DecodeString(params["salt"].(string))
	if err != nil {
		return nil, fmt.Errorf("invalid salt: %w", err)
	}

	// Extract numeric parameters
	// Numbers in JSON are stored as float64, convert to int
	n := int(params["n"].(float64))
	r := int(params["r"].(float64))
	p := int(params["p"].(float64))
	dkLen := int(params["dklen"].(float64))

	// Apply scrypt with the same parameters as during encryption
	return scrypt.Key([]byte(auth), salt, n, r, p, dkLen)
}

// aesCTRXOR performs encryption/decryption using AES in CTR mode
// In CTR mode, encryption and decryption are identical (XOR with keystream)
func aesCTRXOR(key, inText, iv []byte) ([]byte, error) {
	// Create a new AES block with the given key
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	// Check IV length - must match AES block size
	if len(iv) != aes.BlockSize {
		return nil, fmt.Errorf("IV length must be %d, got %d", aes.BlockSize, len(iv))
	}

	// Create buffer for output data of the same size as input
	outText := make([]byte, len(inText))

	// Create CTR stream and apply XOR
	// stream.XORKeyStream simultaneously encrypts or decrypts data
	stream := cipher.NewCTR(block, iv)
	stream.XORKeyStream(outText, inText)

	return outText, nil
}
