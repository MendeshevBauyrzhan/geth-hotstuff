package crypto

// Domain is the signature domain code for different message types.
type Domain uint8

const (
	// signature domain code for block proposal messages from the leader
	DomainPropose Domain = iota
	// signature domain code for vote messages from validators for a block
	DomainVote
)

const (
	// string identifiers for signature domains
	DSTPropose = "HOTSTUFF_PROPOSE_BLS12381G1_XMD:SHA-256_SSWU_RO_"
	DSTVote    = "HOTSTUFF_VOTE_BLS12381G2_XMD:SHA-256_SSWU_RO_"
)

// ToDst returns the unique string identifier of the signature domain for the specified code.
func (d Domain) ToDst() string {
	switch d {
	case DomainPropose:
		return DSTPropose
	case DomainVote:
		return DSTVote
	}
	return ""
}
