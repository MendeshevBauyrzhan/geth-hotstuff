package crypto

// Crypter defines the contract for data involved in cryptographic operations.
type Crypter interface {
	// Domain returns the signature domain of the message.
	Domain() Domain
	// BytesForCrypter returns the serialized representation of the message.
	BytesForCrypter() ([]byte, error)
}

// Signature is the signature interface.
type Signature interface {
	// Compress returns the serialized representation of the signature.
	Compress() ([]byte, error)
	// Uncompress restores the signature from a compressed representation.
	Uncompress([]byte) error
}

// Key is the key interface (secret or public).
type Key interface {
	// Compress returns the serialized representation of the key.
	Compress() ([]byte, error)
	// Uncompress restores the signature from a compressed representation.
	Uncompress([]byte) error
}

// CryptoProvider is the interface for a signing scheme with signature aggregation support.
type CryptoProvider interface {
	// Sign signs a message with the secret key.
	Sign(msg Crypter, sk Key) (Signature, error)
	// Verify verifies the signature with the public key.
	Verify(msg Crypter, sig Signature, pk Key) (bool, error)
	// Aggregate adds a signature to the aggregate.
	Aggregate(aggregate Signature, srs Signature) error
	// AggregateVerify verifies an aggregate with multiple public keys.
	AggregateVerify(msg Crypter, sigs Signature, pks ...Key) (bool, error)
}
