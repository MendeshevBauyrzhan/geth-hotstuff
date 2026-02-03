package crypto

// Domain тип доменного разделения по типам сообщений
type Domain uint8

// Необходимость и достаточность следующих пространств подписей (доменов)
// предоставлена в тексте дипломной работы
const (
	DomainPropose Domain = iota
	DomainVote
)

const (
	DSTPropose = "HOTSTUFF_PROPOSE_BLS12381G1_XMD:SHA-256_SSWU_RO_"
	DSTVote    = "HOTSTUFF_VOTE_BLS12381G2_XMD:SHA-256_SSWU_RO_"
)

func (d Domain) ToDst() string {
	switch d {
	case DomainPropose:
		return DSTPropose
	case DomainVote:
		return DSTVote
	}
	return ""
}
