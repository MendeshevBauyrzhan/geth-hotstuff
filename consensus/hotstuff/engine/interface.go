package ibftengine

import (
	"math/big"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/crypto"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/validator"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/types"
)

// Engine расширяет базовый консенсусный движок Geth/GoQuorum
type Engine interface {
	// Address возвращает адрес текущего узла.
	Address() *crypto.PublicKey
	// Author возвращает адрес узла который валидировал блок.
	Author(header *types.Header) (*crypto.PublicKey, error)
	// Signers возвращает список подписантов из QC который закреплен на указанным блоком
	Signers(header *types.Header) ([]*crypto.PublicKey, error)
	// ExtractGenesisValidators извлекает из Genesis блока список валидаторов
	ExtractGenesisValidators(header *types.Header) (*crypto.PublicKey, error)
	// VerifyBlockProposal проверяет блок на корректность по правилам консенсуса
	// (совмещает VerifyHeader и VerifyUncles)
	VerifyBlockProposal(chain consensus.ChainHeaderReader, block *types.Block, validators validator.ValidatorSet) (time.Duration, error)
	// Проверяет заголовок блока на корректность по правилам консенсуса
	VerifyHeader(chain consensus.ChainHeaderReader, header *types.Header, parents []*types.Header, validators validator.ValidatorSet) error
	// Проверяет дядей блока на корректность по правилам консенсуса
	VerifyUncles(chain consensus.ChainReader, block *types.Block) error
	//
	VerifySeal(chain consensus.ChainHeaderReader, header *types.Header, validators validator.ValidatorSet) error
	Prepare(chain consensus.ChainHeaderReader, header *types.Header, validators validator.ValidatorSet) error
	Finalize(chain consensus.ChainHeaderReader, header *types.Header, state *state.StateDB, txs []*types.Transaction, uncles []*types.Header)
	FinalizeAndAssemble(chain consensus.ChainHeaderReader, header *types.Header, state *state.StateDB, txs []*types.Transaction, uncles []*types.Header, receipts []*types.Receipt) (*types.Block, error)
	Seal(chain consensus.ChainHeaderReader, block *types.Block, validators validator.ValidatorSet) (*types.Block, error)
	SealHash(header *types.Header) common.Hash
	CalcDifficulty(chain consensus.ChainHeaderReader, time uint64, parent *types.Header) *big.Int
	WriteVote(header *types.Header, candidate common.Address, authorize bool) error
	ReadVote(header *types.Header) (candidate common.Address, authorize bool, err error)
}
