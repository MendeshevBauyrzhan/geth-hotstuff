package common

import "errors"

var (
	// ErrInvalidProposal is returned when the block is invalid according to client rules.
	ErrInvalidProposal = errors.New("invalid proposal")

	// ErrUnknownBlock is returned when the specified block does not exist in the local chain.
	ErrUnknownBlock = errors.New("unknown block")

	// ErrInvalidDifficulty is returned if the difficulty field for a HotStuff block is not 1
	// (value 1 is used as a placeholder for EVM compatibility).
	ErrInvalidDifficulty = errors.New("invalid difficulty")

	// ErrInvalidMixDigest is returned if the block's mixDigest field does not have the placeholder assigned.
	ErrInvalidMixDigest = errors.New("invalid HotStuff mix digest")

	// ErrInvalidNonce is returned if the block's nonce field does not have the placeholder assigned.
	ErrInvalidNonce = errors.New("invalid nonce")

	// ErrInvalidUncleHash is returned if the block's uncle list is not empty.
	ErrInvalidUncleHash = errors.New("non empty uncle hash")

	// ErrMismatchTxhashes is returned when the Merkle Root Hash specified in the block header does not match the computed one.
	ErrMismatchTxhashes = errors.New("mismatch transactions hashes")

	// ErrAlreadyVoted is returned when, during vote collection, a validator receives a vote that has already been added to the aggregate.
	ErrAlreadyVoted = errors.New("already voted")

	// ErrExistingSlot is returned when attempting to insert a slot into a position where a slot already exists.
	// (if the QC is valid but the block is different, this means that a Byzantine fault attack
	// has been successful and the network is compromised).
	ErrExistingSlot = errors.New("existing QC on view number")

	// ErrNotExistingSlot is returned when attempting to retrieve or update a non-existent slot.
	ErrNotExistingSlot = errors.New("existing not QC on view number")

	// ErrEmptyDB is returned when there are no slots in the hot storage.
	ErrEmptyDB = errors.New("empty database")

	// ErrInvalidChain is returned when the blockchain structure required by consensus is violated.
	ErrInvalidChain = errors.New("invalid chain")

	// ErrDecodeFailed is returned when there is an error decoding a message.
	ErrDecodeFailed = errors.New("fail to decode HotStuff message")
)
