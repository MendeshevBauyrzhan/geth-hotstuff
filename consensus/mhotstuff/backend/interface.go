package backend

import (
	"github.com/ethereum/go-ethereum/common"
	hottypes "github.com/ethereum/go-ethereum/consensus/mhotstuff/types"
)

// Backend это middleware между клиентом Geth и Pacemaker.
// Он предоставляет Pacemaker методы для доступа к ресурсам клиента Geth.
type Backend interface {
	// Broadcast отправляет сообщение всем валидаторам включая себя.
	Broadcast(*hottypes.ValidatorList, []byte) error
	// Gossip отправляет сообщение всем валидаторам кроме себя.
	Gossip(*hottypes.ValidatorList, []byte) error
	// SendPeer отправляем сообщение указанному валидатору.
	SendPeer(*hottypes.Validator, []byte) error
	// Verify проверяет блок на валидность.
	Verify(hottypes.Proposal) error
	// BuildProposal создаёт новый блок. Транзакции берутся из пула транзакций клиента Geth.
	BuildProposal(common.Hash) (hottypes.Proposal, error)
	// Commit выполняет финализацию блока и вставку его в блок-чейн.
	Commit(hottypes.Proposal, common.Hash, uint64) error
	// LastProposal возвращает последний блок в блок-чейне.
	LastProposal() hottypes.Proposal
	// F возвращает максимально допустимое количество византийских отказов в сети.
	F() uint64
}

// Pacemaker это конечный автомат протокола. Является Conensys Layer клиента Geth.
type Pacemaker interface {
	// Start запускает Pacemaker.
	Start() error
	// Stop останавливает Pacemaker.
	Stop() error
}
