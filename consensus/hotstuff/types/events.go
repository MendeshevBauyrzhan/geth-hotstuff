package types

// MessageEvent событие сообщения, отправляется и принимается консенсусом
type MessageEvent struct {
	Code    uint8
	Payload []byte
}

// FinalCommittedEvent сообщение отправляемое  событие сообщения отправляемого
// клиентом после наступления фазы COMMIT для некоторого блока
type FinalCommittedEvent struct {
}
