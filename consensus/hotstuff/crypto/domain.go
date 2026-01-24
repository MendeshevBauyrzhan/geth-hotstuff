package crypto

// Domain тип доменного разделения по типам сообщений
type Domain uint8

// Необходимость и достаточность следующих пространств подписей (доменов)
// предоставлена в тексте дипломной работы
const (
	DomainPropose Domain = iota
	// DomainNewView пространство подписей лидера над новым блоком
	DomainNewView Domain = iota
	// Пространство подписей узла над агрегатом
	DomainVote
	// Пространство подписей при агрегации в QC
	DomainQC
)

const (
	DSTNewView = "HOTSTUFF_NEWVIEW_BLS12381G1_XMD:SHA-256_SSWU_RO_"
	DSTVote    = "HOTSTUFF_VOTE_BLS12381G2_XMD:SHA-256_SSWU_RO_"
	DSTQC      = "HOTSTUFF_QC_BLS12381G1_XMD:SHA-256_SSWU_RO_"
)

func (d Domain) toDST() string {
	switch d {
	case DomainNewView:
		return DSTNewView
	case DomainVote:
		return DSTVote
	case DomainQC:
		return DSTQC
	}
	return ""
}
