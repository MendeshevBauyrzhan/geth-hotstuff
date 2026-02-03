package backend

import (
	"errors"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus"
	hotcommon "github.com/ethereum/go-ethereum/consensus/hotstuff/common"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/crypto"
	hottypes "github.com/ethereum/go-ethereum/consensus/hotstuff/types"
	"github.com/ethereum/go-ethereum/consensus/istanbul"
	"github.com/ethereum/go-ethereum/p2p"
	"github.com/ethereum/go-ethereum/rlp"
	lru "github.com/hashicorp/golang-lru"
	"golang.org/x/crypto/sha3"
)

const (
	// код сообщения нового блока
	NewBlockMsg = 0x07
	// код сообщения протокола HotStuff
	hotstuffMsg = 0x11
)

var (
	// errDecodeFailed is returned when decode message fails
	errDecodeFailed = errors.New("fail to decode istanbul message")

	// errPayloadReadFailed is returned when qbft message read fails
	errPayloadReadFailed = errors.New("unable to read payload from message")
)

// Protocol возвращает используемый протокол
func (sb *HotStuffBackend) Protocol() consensus.Protocol {
	return consensus.HotStuffProtocol
}

// decode декодирует P2P сообщение
func (sb *HotStuffBackend) decode(msg p2p.Msg) ([]byte, common.Hash, error) {
	var data []byte
	if err := msg.Decode(&data); err != nil {
		return nil, common.Hash{}, errDecodeFailed
	}
	return data, RLPHash(data), nil
}

// HandleMsg реализует consensus.Handler.HandleMsg
func (sb *HotStuffBackend) HandleMsg(addr common.Address, msg p2p.Msg) (bool, error) {
	sb.pacemakerMu.Lock()
	defer sb.pacemakerMu.Unlock()

	// если принятое сообщение с допустимым кодом или блок
	if crypto.Domain(msg.Code).ToDst() != "" || msg.Code == hotstuffMsg {
		// если Pacemaker не запущен
		if !sb.pacemakerStarted {
			return true, istanbul.ErrStoppedEngine
		}
		// декодируем сообщение
		data, hash, err := sb.decode(msg)
		if err != nil {
			return true, errDecodeFailed
		}
		// получение кэша последних сообщений от указанного получателя
		ms, ok := sb.recentMessages.Get(addr)
		var m *lru.ARCCache
		// если для этого адреса уже есть сохраненнные сообщения
		if ok {
			// получаем динамическое значение кэша
			m, _ = ms.(*lru.ARCCache)
		} else {
			// выделяем кэш для данного адреса
			m, _ = lru.NewARC(inmemoryMessages)
			// добавляем созданный кэш сообщений для адреса
			sb.recentMessages.Add(addr, m)
		}
		// добавляем сообщение
		m.Add(hash, true)

		// если полученное сообщение нам уже известноSSS
		if _, ok := sb.knownMessages.Get(hash); ok {
			return true, nil
		}
		// если получили неизвестное сообщение добавляем сообщение
		sb.knownMessages.Add(hash, true)

		// клиент отправляет событие сообщения
		go sb.hotstuffEventMux.Post(hottypes.MessageEvent{
			Code:    uint8(msg.Code),
			Payload: data,
		})
		return true, nil
	}

	return false, nil
}

// SetBroadcaster устанавливает распространитель
func (sb *HotStuffBackend) SetBroadcaster(broadcaster consensus.Broadcaster) {
	sb.broadcaster = broadcaster
}

// NewChainHead отправляет Pacemaker событие утверждения блока (вызывается клиентом).
func (sb *HotStuffBackend) NewChainHead() error {
	sb.pacemakerMu.RLock()
	defer sb.pacemakerMu.RUnlock()
	if !sb.pacemakerStarted {
		return hotcommon.ErrStoppedEngine
	}
	go sb.hotstuffEventMux.Post(hottypes.FinalCommittedEvent{})
	return nil
}

// RLPHash функция хэширует сообщение в формате RLP
func RLPHash(v interface{}) (h common.Hash) {
	hw := sha3.NewLegacyKeccak256()
	rlp.Encode(hw, v)
	hw.Sum(h[:0])
	return h
}
