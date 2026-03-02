package pacemaker

import (
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/backend"
	hotcommon "github.com/ethereum/go-ethereum/consensus/hotstuff/common"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/crypto"
	hottypes "github.com/ethereum/go-ethereum/consensus/hotstuff/types"
	"github.com/ethereum/go-ethereum/consensus/istanbul"
	"github.com/ethereum/go-ethereum/p2p"
	lru "github.com/hashicorp/golang-lru"
)

// hotStuffMsgCode код сообщения протокола HotStuff.

// decode декодирует полученное P2P сообщение.
func (sb *backend.HotStuffBackend) decode(msg p2p.Msg) ([]byte, common.Hash, error) {
	// срез для декодированных данных
	var data []byte
	// декодирование P2P сообщения
	if err := msg.Decode(&data); err != nil {
		return nil, common.Hash{}, hotcommon.ErrDecodeFailed
	}
	// возвращаем также хэш сообщения
	return data, crypto.RLPHash(data), nil
}

// HandleMsg реализует consensus.Handler.
func (sb *backend.HotStuffBackend) HandleMsg(addr common.Address, msg p2p.Msg) (bool, error) {
	// если код сообщения соответствует протоколу HotStuff.
	if msg.Code == hotStuffMsgCode {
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
			m, _ = lru.NewARC(backend.inmemoryMessages)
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
		go sb.HotstuffEventMux.Post(hottypes.MessageEvent{
			Code:    uint8(msg.Code),
			Payload: data,
		})
		return true, nil
	}

	return false, nil
}

// SetBroadcaster устанавливает распространитель
func (sb *backend.HotStuffBackend) SetBroadcaster(broadcaster consensus.Broadcaster) {
	sb.broadcaster = broadcaster
}

// NewChainHead отправляет Pacemaker событие утверждения блока (вызывается клиентом).
func (sb *backend.HotStuffBackend) NewChainHead() error {
	sb.pacemakerMu.RLock()
	defer sb.pacemakerMu.RUnlock()
	if !sb.pacemakerStarted {
		return hotcommon.ErrStoppedEngine
	}
	go sb.HotstuffEventMux.Post(hottypes.FinalCommittedEvent{})
	return nil
}
