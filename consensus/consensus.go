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

// Package consensus implements different Ethereum consensus engines.
package consensus

import (
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethdb"
	"github.com/ethereum/go-ethereum/p2p"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/rpc"
)

// ChainHeaderReader defines a small collection of methods needed to access the local
// blockchain during header verification.
//
// ChainHeaderReader определяет небольшую коллекцию методов необходимых для получения
// доступа к локальной цепочке через верификацию заголовков блоков (вместо чтения всего блока).
type ChainHeaderReader interface {
	// Config retrieves the blockchain's chain configuration.
	//
	// Config возвращает конфигурацию блок-чейна.
	Config() *params.ChainConfig

	// CurrentHeader retrieves the current header from the local chain.
	//
	// CurrentHeader возвращает заголовок последнего блока с локальной цепочки.
	CurrentHeader() *types.Header

	// GetHeader retrieves a block header from the database by hash and number.
	//
	// GetHeader возвращает заголовок запрашиваемого с локальной цепочки блока
	// по его хэшу и высоте.
	GetHeader(hash common.Hash, number uint64) *types.Header

	// GetHeaderByNumber retrieves a block header from the database by number.
	//
	// GetHeaderByNumber возвращает заголовок запрашиваемого с локальной цепочки блока
	// по его высоте.
	GetHeaderByNumber(number uint64) *types.Header

	// GetHeaderByHash retrieves a block header from the database by its hash.
	//
	// GetHeaderByHash возвращает заголовок запрашиваемого с локальной цепочки блока
	// по его хэшу.
	GetHeaderByHash(hash common.Hash) *types.Header
}

// ChainReader defines a small collection of methods needed to access the local
// blockchain during header and/or uncle verification.
//
// ChainReader определяет небольшой набор методов необходимых для доступа к локальной
// цепочке через заголовки блоков или целые блоки.
type ChainReader interface {
	ChainHeaderReader

	// GetBlock retrieves a block from the database by hash and number.
	//
	// Get Block возвращает блок из локальной цепочки по хэшу и высоте.
	GetBlock(hash common.Hash, number uint64) *types.Block
}

// Engine is an algorithm agnostic consensus engine.
//
// Engine движок для алгоритма консенсуса.
type Engine interface {
	// Author retrieves the Ethereum address of the account that minted the given
	// block, which may be different from the header's coinbase if a consensus
	// engine is based on signatures.
	//
	// Author возвращает адрес узла который создал блок.
	Author(header *types.Header) (common.Address, error)

	// VerifyHeader checks whether a header conforms to the consensus rules of a
	// given engine. Verifying the seal may be done optionally here, or explicitly
	// via the VerifySeal method.
	//
	// VerifyHeader проверяет соответствует ли заголовок блока правилам консенсуса
	// заданного движка. Проверка готовности блока к вставке в цепочку может быть выполнена опционально здесь,
	// или явно в методе VerifySeal.
	VerifyHeader(chain ChainHeaderReader, header *types.Header, seal bool) error

	// VerifyHeaders is similar to VerifyHeader, but verifies a batch of headers
	// concurrently. The method returns a quit channel to abort the operations and
	// a results channel to retrieve the async verifications (the order is that of
	// the input slice).
	//
	// VerifyHeaders работает как VerifyHeader, но выполняет пакетную проверку заголовков параллельно.
	// Метод возвращает канал quit для остановки а также канал results для асинхронного извлечения
	// результатов проверки в порядке передачи заголовков.
	VerifyHeaders(chain ChainHeaderReader, headers []*types.Header, seals []bool) (chan<- struct{}, <-chan error)

	// VerifyUncles verifies that the given block's uncles conform to the consensus
	// rules of a given engine.
	//
	// VerifyUncles проверяет соответствия предка заданного блока правилам консенсуса
	// заданного движка.
	VerifyUncles(chain ChainReader, block *types.Block) error

	// Prepare initializes the consensus fields of a block header according to the
	// rules of a particular engine. The changes are executed inline.
	//
	// Prepare инициализирует консенсус-специфичные поля блока согласно правилам заданного
	// движка. Изменения выполняются "на месте".
	Prepare(chain ChainHeaderReader, header *types.Header) error

	// Finalize runs any post-transaction state modifications (e.g. block rewards)
	// but does not assemble the block.
	//
	// Note: The block header and state database might be updated to reflect any
	// consensus rules that happen at finalization (e.g. block rewards).
	//
	// Finalize выполняет финализацию (пост-обработку) блока после выполнения транзакций но
	// не выполняет транзакции блока. При пост обработке в заголовок блока добавляются
	// поля которые не могут быть вычислены только после выполнения транзакций блока.
	Finalize(chain ChainHeaderReader, header *types.Header, state *state.StateDB, txs []*types.Transaction,
		uncles []*types.Header)

	// FinalizeAndAssemble runs any post-transaction state modifications (e.g. block
	// rewards) and assembles the final block.
	//
	// Note: The block header and state database might be updated to reflect any
	// consensus rules that happen at finalization (e.g. block rewards).
	//
	// FinalizeAndAssemble вызывает Finalize и выполняет транзакции блока.
	FinalizeAndAssemble(chain ChainHeaderReader, header *types.Header, state *state.StateDB, txs []*types.Transaction,
		uncles []*types.Header, receipts []*types.Receipt) (*types.Block, error)

	// Seal generates a new sealing request for the given input block and pushes
	// the result into the given channel.
	//
	// Note, the method returns immediately and will send the result async. More
	// than one result may also be returned depending on the consensus algorithm.
	//
	// Seal добавляет консенсус-специфичные поля в блок и отправляет финализированный
	//  блок в очередь на вставку в локальную цепочку.
	// Метод работает асинхронно.
	Seal(chain ChainHeaderReader, block *types.Block, results chan<- *types.Block, stop <-chan struct{}) error

	// SealHash returns the hash of a block prior to it being sealed.
	//
	// SealHash возвращает хэш блока за который голосуют валидаторы, то есть без учёта консенсус-специфичных полей
	// который заполняются под конец а также полей которые заполняются Finalize
	SealHash(header *types.Header) common.Hash

	// CalcDifficulty is the difficulty adjustment algorithm. It returns the difficulty
	// that a new block should have.
	//
	// CalcDifficulty не используется в BFT протколах (использовался в PoW который изначально использовался в Geth)
	CalcDifficulty(chain ChainHeaderReader, time uint64, parent *types.Header) *big.Int

	// APIs returns the RPC APIs this consensus engine provides.
	//
	// APIs Возвращает JSON-RPC API консенсуса
	APIs(chain ChainHeaderReader) []rpc.API

	// Protocol returns the protocol for this consensus
	//
	// Protocol возвращает P2P протокол консенсуса
	Protocol() Protocol

	// Close terminates any background threads maintained by the consensus engine.
	//
	// Close останавливает все горутины консенсуса
	Close() error
}

// Handler should be implemented is the consensus needs to handle and send peer's message
//
// Handler должен быть реализова если консенсус принимает и отправляет сообщения между пирами.
type Handler interface {
	// NewChainHead handles a new head block comes
	//
	// NewChainHead принимает новые заголовки блоков.
	NewChainHead() error

	// HandleMsg handles a message from peer
	//
	// HandleMsg принимает сообщения от пиров
	HandleMsg(address common.Address, data p2p.Msg) (bool, error)

	// SetBroadcaster sets the broadcaster to send message to peers
	//
	// SetBroadcaster устанавливает распространитель сообщения пирам
	SetBroadcaster(Broadcaster)
}

type HotStuff interface {
	Engine

	// Start starts the engine
	//
	// Start начинает движок
	Start(chain ChainHeaderReader, currentBlock func() *types.Block, hasBadBlock func(db ethdb.Reader, hash common.Hash) bool) error

	// Stop stops the engine
	//
	// Stop заканчивает движок
	Stop() error
}

// PoW is a consensus engine based on proof-of-work.
type PoW interface {
	Engine

	// Hashrate returns the current mining hashrate of a PoW consensus engine.
	Hashrate() float64
}

// Istanbul is a consensus engine to avoid byzantine failure
type Istanbul interface {
	Engine

	// Start starts the engine
	Start(chain ChainHeaderReader, currentBlock func() *types.Block, hasBadBlock func(db ethdb.Reader, hash common.Hash) bool) error

	// Stop stops the engine
	Stop() error
}
