package backend

import (
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus"
	hotcommon "github.com/ethereum/go-ethereum/consensus/mhotstuff/common"
	"github.com/ethereum/go-ethereum/consensus/mhotstuff/crypto"
	hottypes "github.com/ethereum/go-ethereum/consensus/mhotstuff/types"
	"github.com/ethereum/go-ethereum/p2p"
	lru "github.com/hashicorp/golang-lru"
)

// hotStuffMsgCode код сообщения протокола HotStuff.

// decode декодирует полученное P2P сообщение.
func (sb *HotStuffBackend) decode(msg p2p.Msg) ([]byte, common.Hash, error) {
	// срез для декодированных данных
	var data []byte
	// декодирование P2P сообщения
	if err := msg.Decode(&data); err != nil {
		sb.Logger.Warn("failed to decode message", "err", err)
		return nil, common.Hash{}, hotcommon.ErrDecodeFailed
	}
	// возвращаем также хэш сообщения
	return data, crypto.RLPHash(data), nil
}

// HandleMsg реализует consensus.Handler.
func (sb *HotStuffBackend) HandleMsg(addr common.Address, msg p2p.Msg) (bool, error) {
	// если код сообщения соответствует протоколу HotStuff.
	if msg.Code == hotcommon.HotStuffMsgCode {
		// декодируем сообщение
		data, hash, err := sb.decode(msg)
		if err != nil {
			return true, hotcommon.ErrDecodeFailed
		}
		// получение кэша последних сообщений от указанного получателя
		ms, ok := sb.knownMessages.Get(addr)
		var m *lru.ARCCache
		// если для этого адреса уже есть сохраненнные сообщения
		if ok {
			// получаем динамическое значение кэша
			m, _ = ms.(*lru.ARCCache)
		} else {
			// выделяем кэш для данного адреса
			m, _ = lru.NewARC(inmemoryMessages)
			// добавляем созданный кэш сообщений для адреса
			sb.knownMessages.Add(addr, m)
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
		go sb.HotStuffEventMux.Post(hottypes.MessageEvent{
			Code:    uint8(msg.Code),
			Payload: data,
		})
		return true, nil
	}

	return false, nil
}

// SetBroadcaster устанавливает распространитель.
func (sb *HotStuffBackend) SetBroadcaster(broadcaster consensus.Broadcaster) {
	sb.broadcaster = broadcaster
}

// NewChainHead обрабатывает событие получения нового блока.
func (sb *HotStuffBackend) NewChainHead() error {
	return nil
}
