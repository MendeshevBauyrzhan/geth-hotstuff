package backend

import (
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus"
	hotcommon "github.com/ethereum/go-ethereum/consensus/mhotstuff/common"
	"github.com/ethereum/go-ethereum/consensus/mhotstuff/crypto"
	"github.com/ethereum/go-ethereum/p2p"
	lru "github.com/hashicorp/golang-lru"
)

// decode decodes a received P2P message.
func (sb *HotStuffBackend) decode(msg p2p.Msg) ([]byte, common.Hash, error) {
	// slice for decoded data
	var data []byte
	// decode P2P message
	if err := msg.Decode(&data); err != nil {
		sb.Logger.Warn("failed to decode message", "err", err)
		return nil, common.Hash{}, hotcommon.ErrDecodeFailed
	}
	// also return the message hash
	return data, crypto.RLPHash(data), nil
}

// HandleMsg implements consensus.Handler.
func (sb *HotStuffBackend) HandleMsg(addr common.Address, msg p2p.Msg) (bool, error) {
	if msg.Code == hotcommon.HotStuffMsgCode {
		// decode the message
		data, hash, err := sb.decode(msg)
		if err != nil {
			return true, hotcommon.ErrDecodeFailed
		}
		// retrieve cache of recent messages from the specified recipient
		ms, ok := sb.knownMessages.Get(addr)
		var m *lru.ARCCache
		// if there are already saved messages for this address
		if ok {
			// get the dynamic cache value
			m, _ = ms.(*lru.ARCCache)
		} else {
			// allocate cache for this address
			m, _ = lru.NewARC(inmemoryMessages)
			// add the created message cache for the address
			sb.knownMessages.Add(addr, m)
		}
		// add the message
		m.Add(hash, true)

		// if the received message is already known to us
		if _, ok := sb.knownMessages.Get(hash); ok {
			return true, nil
		}
		// if we received an unknown message, add the message
		sb.knownMessages.Add(hash, true)

		// client sends message event
		go func() {
			err = sb.HotStuffEventMux.Post(data)
			if err != nil {
				sb.Logger.Debug("HandleMsg failed posting event:", "err", err)
			}
		}()
		return true, nil
	}
	return false, nil
}

// SetBroadcaster sets the broadcaster.
func (sb *HotStuffBackend) SetBroadcaster(broadcaster consensus.Broadcaster) {
	sb.broadcaster = broadcaster
}

// NewChainHead handles the event of receiving a new block.
func (sb *HotStuffBackend) NewChainHead() error {
	return nil
}
