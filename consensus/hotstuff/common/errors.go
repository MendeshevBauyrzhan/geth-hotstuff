package common

import "errors"

var (
	// ErrInvalidProposal возвращается когда блок не корректный по правилам клиента.
	ErrInvalidProposal = errors.New("invalid proposal")

	// ErrUnknownBlock возвращается когда указанного блока не существует в локальной цепочке.
	ErrUnknownBlock = errors.New("unknown block")

	// ErrInvalidDifficulty возвращается если поле difficulty для HotStuff блока не равен 1
	// (значение 1 используется как заглушка для совместимости с EVM)
	ErrInvalidDifficulty = errors.New("invalid difficulty")

	// ErrInvalidMixDigest возвращается если полю mixDigest блока не присвоена заглушка.
	ErrInvalidMixDigest = errors.New("invalid HotStuff mix digest")

	// ErrInvalidNonce возвращается если полю nonce блока не присвоена заглушка.
	ErrInvalidNonce = errors.New("invalid nonce")

	// ErrInvalidUncleHash возвращается если список дядей блока не пустой.
	ErrInvalidUncleHash = errors.New("non empty uncle hash")

	// ErrMismatchTxhashes когда Merkle Root Hash указанный в заголовке блока не соответствует вычисленному.
	ErrMismatchTxhashes = errors.New("mismatch transactions hashes")

	// Возвращается когда при сборе голосов, валидатор получает голос который уже добавлен в агрегат
	ErrAlreadyVoted = errors.New("already voted")

	// ErrExistingSlot возвращается при попытке вставки слота на место где уже есть слот.
	// (если QC валидный но блок другой то это означает то что атака византийских отказов
	// была проведена успешно и сеть скомпрометирована).
	ErrExistingSlot = errors.New("existing QC on view number")

	// ErrNotExistingSlot возвращается при попытке получения или обновления не существующего слота.
	ErrNotExistingSlot = errors.New("existing not QC on view number")

	// ErrEmptyDB возвращается если в горячем хранилище нету слотов.
	ErrEmptyDB = errors.New("empty database")

	// ErrInvalidChain возвращается при нарушении требуемой консенсусом структуры блок-чейна.
	ErrInvalidChain = errors.New("invalid chain")

	// ErrDecodeFailed возвращается при ошибке декодироавния сообщения.
	ErrDecodeFailed = errors.New("fail to decode HotStuff message")
)
