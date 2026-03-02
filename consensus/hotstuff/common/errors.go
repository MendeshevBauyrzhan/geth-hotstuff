package common

import "errors"

var (
	// ErrInvalidProposal возвращается когда блок не корректный по правилам клиента.
	ErrInvalidProposal = errors.New("invalid proposal")

	// ErrInvalidSignature вовзращается когда подпись не подписана указанным подписантом.
	ErrInvalidSignature = errors.New("invalid signature")

	// ErrUnknownBlock возвращается когда указанного блока не существует в локальной цепочке.
	ErrUnknownBlock = errors.New("unknown block")

	// ErrUnauthorized возвращается если заголовок блока подписан неизвестным валидатором.
	ErrUnauthorized = errors.New("unauthorized")

	// ErrInvalidDifficulty возвращается если поле difficulty для HotStuff блока не равен 1
	// (значение 1 используется как заглушка для совместимости с EVM)
	ErrInvalidDifficulty = errors.New("invalid difficulty")

	// ErrInvalidMixDigest возвращается если полю mixDigest блока не присвоена заглушка.
	ErrInvalidMixDigest = errors.New("invalid Istanbul mix digest")

	// ErrInvalidNonce возвращается если полю nonce блока не присвоена заглушка.
	ErrInvalidNonce = errors.New("invalid nonce")

	// ErrInvalidUncleHash возвращается если список дядей блока не пустой.
	ErrInvalidUncleHash = errors.New("non empty uncle hash")

	// ErrInvalidTimestamp возвращается если временная метка блока меньше чем временная метка прошлого блока + минимальный интервал.
	ErrInvalidTimestamp = errors.New("invalid timestamp")

	// ErrInvalidCommittedSeals is returned if the committed seal is not signed by any of parent validators.
	ErrInvalidCommittedSeals = errors.New("invalid committed seals")

	// ErrEmptyCommittedSeals is returned if the field of committed seals is zero.
	ErrEmptyCommittedSeals = errors.New("zero committed seals")

	// ErrMismatchTxhashes is returned if the TxHash in header is mismatch.
	ErrMismatchTxhashes = errors.New("mismatch transactions hashes")

	// ErrInconsistentSubject is returned when received subject is different from
	// current subject.
	ErrInconsistentSubject = errors.New("inconsistent subjects")

	// ErrNotFromProposer is returned when received message is supposed to be from
	// proposer.
	ErrNotFromProposer = errors.New("message does not come from proposer")

	// ErrIgnored is returned when a message was ignored.
	ErrIgnored = errors.New("message is ignored")

	// ErrFutureMessage is returned when current view is earlier than the
	// view of the received message.
	ErrFutureMessage = errors.New("future message")

	// ErrOldMessage is returned when the received message's view is earlier
	// than current view.
	ErrOldMessage = errors.New("old message")

	// ErrInvalidMessage is returned when the message is malformed.
	ErrInvalidMessage = errors.New("invalid message")

	// ErrFailedDecodePreprepare is returned when the PRE-PREPARE message is malformed.
	ErrFailedDecodePreprepare = errors.New("failed to decode PRE-PREPARE message")

	// ErrFailedDecodePrepare is returned when the PREPARE message is malformed.
	ErrFailedDecodePrepare = errors.New("failed to decode PREPARE message")

	// ErrFailedDecodeCommit is returned when the COMMIT message is malformed.
	ErrFailedDecodeCommit = errors.New("failed to decode COMMIT message")

	// ErrFailedDecodeRoundChange is returned when the COMMIT message is malformed.
	ErrFailedDecodeRoundChange = errors.New("failed to decode ROUND-CHANGE message")

	// ErrFailedDecodeMessageSet is returned when the message set is malformed.
	// ErrFailedDecodeMessageSet = errors.New("failed to decode message set")
	// ErrInvalidSigner is returned when the message is signed by a validator different than message sender
	ErrInvalidSigner  = errors.New("message not signed by the sender")
	ErrInvalidGenesis = errors.New("genesis must only specify single validator mode for block zero")

	// ErrUnauthorizedAddress возвращается когда заданный адрес не может быть найден в текущем
	// списке валидаторов.
	ErrUnauthorizedAddress = errors.New("unauthorized address")
	// ErrStoppedEngine возвращается если движок консенсуса остановился
	ErrStoppedEngine = errors.New("stopped engine")
	// ErrStartedEngine возвращается если движок консенсуса уже работает
	ErrStartedEngine = errors.New("started engine")

	// Возвращается когда при сборе голосов, валидатор получает голос который уже добавлен в агрегат
	ErrAlreadyVoted = errors.New("already voted")

	ErrExistingQC   = errors.New("existing QC on view number")
	ErrEmptyDB      = errors.New("empty database")
	ErrInvalidChain = errors.New("invalid chain")
	ErrDecodeFailed = errors.New("fail to decode istanbul message")
)
