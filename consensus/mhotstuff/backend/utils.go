package backend

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// getAddressesFromStaticNodes извлекает Ethereum адреса из static-nodes.json
func getAddressesFromStaticNodes(nodeDir string) ([]common.Address, error) {
	staticNodesPath := filepath.Join(nodeDir, "geth", "static-nodes.json")

	data, err := os.ReadFile(staticNodesPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read static-nodes.json: %w", err)
	}

	var enodes []string
	if err := json.Unmarshal(data, &enodes); err != nil {
		return nil, fmt.Errorf("failed to parse static-nodes.json: %w", err)
	}

	var addresses []common.Address
	for _, enode := range enodes {
		addr, err := extractAddressFromEnode(enode)
		if err != nil {
			continue // пропускаем ошибочные enode
		}
		addresses = append(addresses, addr)
	}

	return addresses, nil
}

func extractAddressFromEnode(enode string) (common.Address, error) {
	// Убираем префикс "enode://"
	trimmed := strings.TrimPrefix(enode, "enode://")

	// Находим '@'
	atIndex := strings.Index(trimmed, "@")
	if atIndex == -1 {
		return common.Address{}, fmt.Errorf("invalid enode format")
	}

	// Извлекаем публичный ключ (128 hex символов = 64 байта)
	pubkeyHex := trimmed[:atIndex]
	if len(pubkeyHex) != 128 {
		return common.Address{}, fmt.Errorf("invalid pubkey length: %d", len(pubkeyHex))
	}

	// Декодируем hex в байты (64 байта координат)
	pubkeyBytes, err := hex.DecodeString(pubkeyHex)
	if err != nil {
		return common.Address{}, err
	}

	// Восстанавливаем полный публичный ключ (добавляем байт 0x04)
	fullPubkey := append([]byte{0x04}, pubkeyBytes...)

	// Парсим как secp256k1 ключ
	pubkey, err := crypto.UnmarshalPubkey(fullPubkey)
	if err != nil {
		return common.Address{}, err
	}

	return crypto.PubkeyToAddress(*pubkey), nil
}
