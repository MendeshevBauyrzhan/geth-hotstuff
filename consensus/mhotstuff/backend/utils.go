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

// getAddressesFromStaticNodes extracts Ethereum addresses from static-nodes.json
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
			continue // skip invalid enodes
		}
		addresses = append(addresses, addr)
	}

	return addresses, nil
}

func extractAddressFromEnode(enode string) (common.Address, error) {
	// Remove "enode://" prefix
	trimmed := strings.TrimPrefix(enode, "enode://")

	// Find '@'
	atIndex := strings.Index(trimmed, "@")
	if atIndex == -1 {
		return common.Address{}, fmt.Errorf("invalid enode format")
	}

	// Extract public key (128 hex characters = 64 bytes)
	pubkeyHex := trimmed[:atIndex]
	if len(pubkeyHex) != 128 {
		return common.Address{}, fmt.Errorf("invalid pubkey length: %d", len(pubkeyHex))
	}

	// Decode hex to bytes (64 bytes of coordinates)
	pubkeyBytes, err := hex.DecodeString(pubkeyHex)
	if err != nil {
		return common.Address{}, err
	}

	// Reconstruct full public key (add 0x04 byte)
	fullPubkey := append([]byte{0x04}, pubkeyBytes...)

	// Parse as secp256k1 key
	pubkey, err := crypto.UnmarshalPubkey(fullPubkey)
	if err != nil {
		return common.Address{}, err
	}

	return crypto.PubkeyToAddress(*pubkey), nil
}
