package crypto

// Crypter определяет контракт для данных, участвующих в криптографических операциях.
type Crypter interface {
	// Domain возвращает пространство подписей сообщения.
	Domain() Domain
	// BytesForCrypter возвращает сериализованное представление сообщения.
	BytesForCrypter() ([]byte, error)
}

// Signature интерфейс подписи.
type Signature interface {
	// Compress возвращает сериализованное представление подписи.
	Compress() ([]byte, error)
	// Uncompress восстанавливает подпись из сжатого представления.
	Uncompress([]byte) error
}

// Key интерфейс ключа (секретного или пу
// бличного).
type Key interface {
	// Compress возвращает сериализованное представление ключа.
	Compress() ([]byte, error)
	// Uncompress восстанавливает подпись из сжатого представления.
	Uncompress([]byte) error
}

// CryptoProvider интерфейс схемы подписания с поддержкой агрегации подписей.
type CryptoProvider interface {
	// Sign подписывает сообщение секретным ключом.
	Sign(msg Crypter, sk Key) (Signature, error)
	// Verify верифицирует подпись публичным ключом.
	Verify(msg Crypter, sig Signature, pk Key) (bool, error)
	// Aggregate добавляет подпись к агрегату.
	Aggregate(aggregate Signature, srs Signature) error
	// AggregateVerify верифицирует агрегат множеством публичных ключей.
	AggregateVerify(msg Crypter, sigs Signature, pks ...Key) (bool, error)
}
