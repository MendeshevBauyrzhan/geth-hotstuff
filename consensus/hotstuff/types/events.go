package types

// RequestEvent is posted to propose a proposal
type RequestEvent struct {
	Proposal
}

// MessageEvent событие отправления или получения консенсусных сообщений
type MessageEvent struct {
	Code    uint64
	Payload []byte
}

// FinalCommittedEvent сообщение отправляемое  событие сообщения отправляемого
// клиентом после наступления фазы COMMIT для некоторого блока
type FinalCommittedEvent struct {
}
