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
	// StandardScryptN - стандартный параметр N для алгоритма Scrypt (высокая безопасность)
	StandardScryptN = 1 << 18

	// StandardScryptP - стандартный параметр P для алгоритма Scrypt
	StandardScryptP = 1

	// LightScryptN - облегченный параметр N для тестирования (меньше ресурсов)
	LightScryptN = 1 << 12

	// LightScryptP - облегченный параметр P для тестирования
	LightScryptP = 6

	// scryptR - параметр R для Scrypt (фиксированное значение 8)
	scryptR = 8
	// scryptDKLen - длина производного ключа в байтах
	scryptDKLen = 32
	// keyHeaderKDF - идентификатор используемой KDF функции
	keyHeaderKDF = "scrypt"
)

// CryptoJSON представляет структуру зашифрованного ключа в формате JSON
type CryptoJSON struct {
	Cipher       string                 `json:"cipher"`       // Название алгоритма шифрования
	CipherText   string                 `json:"ciphertext"`   // Зашифрованные данные в hex формате
	CipherParams CipherParamsJSON       `json:"cipherparams"` // Параметры шифрования
	KDF          string                 `json:"kdf"`          // Функция формирования ключа (KDF)
	KDFParams    map[string]interface{} `json:"kdfparams"`    // Параметры KDF
	MAC          string                 `json:"mac"`          // Код аутентификации сообщения
}

// CipherParamsJSON содержит параметры для алгоритма шифрования
type CipherParamsJSON struct {
	IV string `json:"iv"` // Вектор инициализации (IV) в hex формате
}

// EncryptBLSKey шифрует BLS приватный ключ с использованием пароля
func EncryptBLSKey(privKey []byte, auth string, scryptN, scryptP int) (CryptoJSON, error) {
	// Генерируем случайную соль для KDF
	// Соль предотвращает атаки по радужным таблицам
	salt := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return CryptoJSON{}, err
	}

	// Применяем scrypt для получения ключа из пароля и соли
	// scrypt - медленная функция, устойчивая к аппаратным атакам
	derivedKey, err := scrypt.Key([]byte(auth), salt, scryptN, scryptR, scryptP, scryptDKLen)
	if err != nil {
		return CryptoJSON{}, err
	}
	// Первые 16 байт используются как ключ шифрования
	encryptKey := derivedKey[:16]

	// Генерируем случайный вектор инициализации (IV)
	// IV должен быть уникальным для каждого шифрования
	iv := make([]byte, aes.BlockSize)
	if _, err := io.ReadFull(rand.Reader, iv); err != nil {
		return CryptoJSON{}, err
	}

	// Шифруем приватный ключ с использованием AES в режиме CTR
	// CTR режим превращает блочный шифр в поточный
	cipherText, err := aesCTRXOR(encryptKey, privKey, iv)
	if err != nil {
		return CryptoJSON{}, err
	}

	// Вычисляем MAC (Message Authentication Code)
	// MAC защищает от модификации зашифрованных данных
	// Используются последние 16 байт производного ключа
	mac := crypto.Keccak256(derivedKey[16:32], cipherText)

	// Подготавливаем параметры scrypt для сохранения
	// Эти параметры понадобятся при расшифровке
	scryptParams := map[string]interface{}{
		"n":     scryptN,
		"r":     scryptR,
		"p":     scryptP,
		"dklen": scryptDKLen,
		"salt":  hex.EncodeToString(salt),
	}

	// Параметры шифрования содержат IV
	cipherParams := CipherParamsJSON{
		IV: hex.EncodeToString(iv),
	}

	// Возвращаем полную структуру с зашифрованными данными
	return CryptoJSON{
		Cipher:       "aes-128-ctr",
		CipherText:   hex.EncodeToString(cipherText),
		CipherParams: cipherParams,
		KDF:          keyHeaderKDF,
		KDFParams:    scryptParams,
		MAC:          hex.EncodeToString(mac),
	}, nil
}

// DecryptBLSKey расшифровывает BLS приватный ключ из структуры CryptoJSON
func DecryptBLSKey(cryptoJSON CryptoJSON, auth string) ([]byte, error) {
	// Проверяем, что используется поддерживаемый алгоритм шифрования
	if cryptoJSON.Cipher != "aes-128-ctr" {
		return nil, fmt.Errorf("неподдерживаемый алгоритм шифрования: %s", cryptoJSON.Cipher)
	}

	// Декодируем все hex-поля в байтовые массивы
	// MAC - код аутентификации
	mac, err := hex.DecodeString(cryptoJSON.MAC)
	if err != nil {
		return nil, fmt.Errorf("некорректный MAC: %w", err)
	}

	// IV - вектор инициализации
	iv, err := hex.DecodeString(cryptoJSON.CipherParams.IV)
	if err != nil {
		return nil, fmt.Errorf("некорректный IV: %w", err)
	}

	// Зашифрованный текст
	cipherText, err := hex.DecodeString(cryptoJSON.CipherText)
	if err != nil {
		return nil, fmt.Errorf("некорректный шифротекст: %w", err)
	}

	// Восстанавливаем ключ из пароля с использованием сохраненных параметров scrypt
	derivedKey, err := getScryptKey(cryptoJSON, auth)
	if err != nil {
		return nil, err
	}

	// Проверяем MAC для аутентификации
	// MAC должен совпадать - это гарантирует, что пароль верный и данные не повреждены
	calculatedMAC := crypto.Keccak256(derivedKey[16:32], cipherText)
	if !bytes.Equal(calculatedMAC, mac) {
		return nil, errors.New("не удалось расшифровать ключ: неверный пароль")
	}

	// Расшифровываем данные
	// Используем первые 16 байт производного ключа как ключ шифрования
	plainText, err := aesCTRXOR(derivedKey[:16], cipherText, iv)
	if err != nil {
		return nil, err
	}

	return plainText, nil
}

// getScryptKey извлекает параметры scrypt из CryptoJSON и формирует ключ
// Вспомогательная функция для DecryptBLSKey
func getScryptKey(cryptoJSON CryptoJSON, auth string) ([]byte, error) {
	// Получаем карту параметров
	params := cryptoJSON.KDFParams

	// Декодируем соль из hex
	salt, err := hex.DecodeString(params["salt"].(string))
	if err != nil {
		return nil, fmt.Errorf("некорректная соль: %w", err)
	}

	// Извлекаем числовые параметры
	// В JSON числа хранятся как float64, преобразуем в int
	n := int(params["n"].(float64))
	r := int(params["r"].(float64))
	p := int(params["p"].(float64))
	dkLen := int(params["dklen"].(float64))

	// Применяем scrypt с теми же параметрами, что и при шифровании
	return scrypt.Key([]byte(auth), salt, n, r, p, dkLen)
}

// aesCTRXOR выполняет шифрование/дешифрование с использованием AES в режиме CTR
// В режиме CTR шифрование и дешифрование идентичны (XOR с ключевым потоком)
func aesCTRXOR(key, inText, iv []byte) ([]byte, error) {
	// Создаем новый AES блок с заданным ключом
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	// Проверяем длину IV - должна соответствовать размеру блока AES
	if len(iv) != aes.BlockSize {
		return nil, fmt.Errorf("длина IV должна быть %d, получено %d", aes.BlockSize, len(iv))
	}

	// Создаем буфер для выходных данных того же размера, что и входные
	outText := make([]byte, len(inText))

	// Создаем поток CTR и применяем XOR
	// stream.XORKeyStream одновременно шифрует или расшифровывает данные
	stream := cipher.NewCTR(block, iv)
	stream.XORKeyStream(outText, inText)

	return outText, nil
}
