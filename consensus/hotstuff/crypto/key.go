package crypto

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	blst "github.com/supranational/blst/bindings/go"
)

// keyStore интерфейс хранилища ключей
type keyStore interface {
	// GetKey дешифрует и возвращает ключ.
	GetKey(filename string, auth string) (*SecretKey, error)
	// StoreKey шифрует и записывает ключ.
	StoreKey(filename string, k *SecretKey, auth string) error
	// JoinPath формирует абсолютный путь к хранилищу ключей.
	JoinPath(filename string) string
}

// plainKeyJSON JSON object для записи ключа в хранилище
type plainKeyJSON struct {
	PrivateKey string `json:"privatekey"`
}

// encryptedKeyJSON JSON object получаемое при чтении шифрованного ключа из хранилища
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

	// восстанавливаем секретный ключ из string
	sk, err := DeriveSecretKeyFromString(keyJSON.PrivateKey)
	if err != nil {
		return err
	}
	k.sk = sk.sk

	return nil
}

// newKey генерирует новый секретный ключ
func newKey(rand io.Reader) (*SecretKey, error) {
	seed := make([]byte, 32)
	if _, err := io.ReadFull(rand, seed); err != nil {
		return nil, err
	}
	return &SecretKey{blst.KeyGen(seed)}, nil
}

// storeNewKey сохраняет ключ в хранилище ключей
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

// writeKeyFile атомарно записывает файл с ключами в указанную директорию.
func writeKeyFile(file string, content []byte) error {
	// создаём временный файл
	tmp, err := os.CreateTemp(filepath.Dir(file), "tmp-"+filepath.Base(file))
	if err != nil {
		return fmt.Errorf("failed to create temp file: %w", err)
	}
	tmpName := tmp.Name()

	// гарантированное закрытие и удаление файла
	defer func() {
		tmp.Close()
		if err != nil {
			os.Remove(tmpName)
		}
	}()

	// запись данных в временный файл
	if _, err = tmp.Write(content); err != nil {
		return fmt.Errorf("failed to write temp file: %w", err)
	}

	// записываем временный файл в диск
	if err = tmp.Sync(); err != nil {
		return fmt.Errorf("failed to sync temp file: %w", err)
	}

	// закрываем файл
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("failed to close temp file: %w", err)
	}

	// переименовываем файл
	if err = os.Rename(tmpName, file); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("failed to rename temp file: %w", err)
	}

	return nil
}
