package crypto

// Domain код пространства подписей для разных видов сообщений.
type Domain uint8

const (
	// код пространства подписей для сообщений предложения блока лидером
	DomainPropose Domain = iota
	// код пространства подписей для сообщений голоса валидаторов за блок
	DomainVote
)

const (
	// строковые идентификаторы пространства подписей
	DSTPropose = "HOTSTUFF_PROPOSE_BLS12381G1_XMD:SHA-256_SSWU_RO_"
	DSTVote    = "HOTSTUFF_VOTE_BLS12381G2_XMD:SHA-256_SSWU_RO_"
)

// ToDst возвращает уникальный строковой идентификатор пространства подписей для указанного кода.
func (d Domain) ToDst() string {
	switch d {
	case DomainPropose:
		return DSTPropose
	case DomainVote:
		return DSTVote
	}
	return ""
}
