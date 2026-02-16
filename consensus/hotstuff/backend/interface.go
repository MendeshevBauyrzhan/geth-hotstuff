package backend

import (
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus"
	hottypes "github.com/ethereum/go-ethereum/consensus/hotstuff/types"
	"github.com/ethereum/go-ethereum/event"
)

// Backend предоставляет методы для Pacemaker для доступа к ресурсам GoQuorum.
type Backend interface {
	// EventMux возвращает используемый мьютекс отправки/приемы событий.
	EventMux() *event.TypeMux
	// Broadcast отправляет сообщение всем валидаторам включая себя.
	Broadcast(vals *hottypes.ValidatorSet, payload []byte) error
	// SendPeer отправка сообщения конкретному пиру
	SendPeer(val *hottypes.Validator, payload []byte) error
	// Gossip отправляем сообщение всем валидаторам кроме себя.
	Gossip(vals *hottypes.ValidatorSet, code uint64, payload []byte) error
	// Commit отправляет блок на утверждение клиенту.
	Commit(proposal hottypes.Proposal, sequence uint64) error
	// Verify проверяет блок на валидность по правилам консенсуса.
	Verify(hottypes.Proposal) (time.Duration, error)
	// LastProposal возвращает последний утверждённый блок а также адрес валидатора который утвердил блок
	LastProposal() (hottypes.Proposal, hottypes.Validator)
	// HasPropsal проверяет есть ли этот блок в блок-чейне
	HasPropsal(hash common.Hash, number uint64) bool
	// HasBadProposal обращается к клиенту и проверяет помечен ли хэш данного блока как не валидный по правилам клиента.
	HasBadProposal(hash common.Hash) bool
	CheckDoubleSpend(proposal hottypes.Proposal)
}

// Engine консенсусный движок HotStuff.
type BFTEngine interface {
	consensus.Engine
}

// Pacemaker интерфейс ядра протокола HotStuff
type Pacemaker interface {
	New(Backend) Pacemaker
	// запуск протокола
	Start() error
	// остановка протокола
	Stop() error
}
