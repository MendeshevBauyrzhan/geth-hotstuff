// Copyright 2017 The go-ethereum Authors
// This file is part of the go-ethereum library.
//
// The go-ethereum library is free software: you can redistribute it and/or modify
// it under the terms of the GNU Lesser General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// The go-ethereum library is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
// GNU Lesser General Public License for more details.
//
// You should have received a copy of the GNU Lesser General Public License
// along with the go-ethereum library. If not, see <http://www.gnu.org/licenses/>.

package blskeystore

import (
	"math/big"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts"
	"github.com/ethereum/go-ethereum/core/types"
)

// keystoreWallet implements the accounts.Wallet interface for the original
// keystore.
type keystoreWallet struct {
	account  accounts.Account // Single account contained in this wallet
	keystore *KeyStore        // Keystore where the account originates from
}

// URL implements accounts.Wallet, returning the URL of the account within.
func (w *keystoreWallet) URL() accounts.URL {
	return w.account.URL
}

// Status implements accounts.Wallet, returning whether the account held by the
// keystore wallet is unlocked or not.
func (w *keystoreWallet) Status() (string, error) {
	w.keystore.mu.RLock()
	defer w.keystore.mu.RUnlock()

	if _, ok := w.keystore.unlocked[w.account.Address]; ok {
		return "Unlocked", nil
	}
	return "Locked", nil
}

// Open implements accounts.Wallet, but is a noop for plain wallets since there
// is no connection or decryption step necessary to access the list of accounts.
func (w *keystoreWallet) Open(passphrase string) error { return nil }

// Close implements accounts.Wallet, but is a noop for plain wallets since there
// is no meaningful open operation.
func (w *keystoreWallet) Close() error { return nil }

// Accounts implements accounts.Wallet, returning an account list consisting of
// a single account that the plain keystore wallet contains.
func (w *keystoreWallet) Accounts() []accounts.Account {
	return []accounts.Account{w.account}
}

// Contains implements accounts.Wallet, returning whether a particular account is
// or is not wrapped by this wallet instance.
func (w *keystoreWallet) Contains(account accounts.Account) bool {
	return account.Address == w.account.Address && (account.URL == (accounts.URL{}) || account.URL == w.account.URL)
}

// Derive implements accounts.Wallet, but is a noop for plain wallets since there
// is no notion of hierarchical account derivation for plain keystore accounts.
func (w *keystoreWallet) Derive(path accounts.DerivationPath, pin bool) (accounts.Account, error) {
	return accounts.Account{}, accounts.ErrNotSupported
}

func (w *keystoreWallet) SelfDerive(bases []accounts.DerivationPath, chain ethereum.ChainStateReader) {
	// метод не используется в BLS
	// оставлен лишь для совместимости с Wallet/WalletEvent
	// так как изменение или создание собственного интерфейса
	// потребует изменений нескольких модулей Geth
	// что является не целесообразным решением
}

func (w *keystoreWallet) SignData(account accounts.Account, mimeType string, data []byte) ([]byte, error) {
	// метод не используется в BLS
	// оставлен лишь для совместимости с Wallet/WalletEvent
	// так как изменение или создание собственного интерфейса
	// потребует изменений нескольких модулей Geth
	// что является не целесообразным решением
	return nil, nil
}

func (w *keystoreWallet) SignDataWithPassphrase(account accounts.Account, passphrase, mimeType string, data []byte) ([]byte, error) {
	// метод не используется в BLS
	// оставлен лишь для совместимости с Wallet/WalletEvent
	// так как изменение или создание собственного интерфейса
	// потребует изменений нескольких модулей Geth
	// что является не целесообразным решением
	return nil, nil
}

func (w *keystoreWallet) SignText(account accounts.Account, text []byte) ([]byte, error) {
	// метод не используется в BLS
	// оставлен лишь для совместимости с Wallet/WalletEvent
	// так как изменение или создание собственного интерфейса
	// потребует изменений нескольких модулей Geth
	// что является не целесообразным решением
	return nil, nil
}

func (w *keystoreWallet) SignTextWithPassphrase(account accounts.Account, passphrase string, hash []byte) ([]byte, error) {
	// метод не используется в BLS
	// оставлен лишь для совместимости с Wallet/WalletEvent
	// так как изменение или создание собственного интерфейса
	// потребует изменений нескольких модулей Geth
	// что является не целесообразным решением
	return nil, nil
}

func (w *keystoreWallet) SignTx(account accounts.Account, tx *types.Transaction, chainID *big.Int) (*types.Transaction, error) {
	// метод не используется в BLS
	// оставлен лишь для совместимости с Wallet/WalletEvent
	// так как изменение или создание собственного интерфейса
	// потребует изменений нескольких модулей Geth
	// что является не целесообразным решением
	return nil, nil
}

func (w *keystoreWallet) SignTxWithPassphrase(account accounts.Account, passphrase string, tx *types.Transaction, chainID *big.Int) (*types.Transaction, error) {
	// метод не используется в BLS
	// оставлен лишь для совместимости с Wallet/WalletEvent
	// так как изменение или создание собственного интерфейса
	// потребует изменений нескольких модулей Geth
	// что является не целесообразным решением
	return nil, nil
}
