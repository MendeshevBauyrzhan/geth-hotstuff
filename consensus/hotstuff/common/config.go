package common

import (
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/validator"
)

// ProposerPolicyId код политики вычисления лидера раунда
type ProposerPolicyId uint64

const (
	RoundRobin ProposerPolicyId = iota
)

// ProposerPolicy описывает политику выбора валидатора раунда
type ProposerPolicy struct {
	// Id код политики выбора валидатора
	Id ProposerPolicyId
	// By политика сортировки валидаторов
	By validator.ValidatorSortByFunc
	// Registry реестр валидаторов сети
	registry validator.ValidatorSet
}

// NewRoundRobinProposerPolicy возвращает политику выбора валидатора Round-Robin и с сортировкой по умолчанию.
func NewRoundRobinProposerPolicy() *ProposerPolicy {
	return NewProposerPolicy(RoundRobin)
}

// NewProposerPolicy возвращает указанную политику выбора валидатора с сортировкой по умолчанию.
// (сортировка по лексиграфическому порядку выбрана по умолчанию)
func NewProposerPolicy(id ProposerPolicyId) *ProposerPolicy {
	return NewProposerPolicyByIdAndSortFunc(id, validator.ValidatorSortByString())
}

// NewProposerPolicyByIdAndSortFunc возвращает указанную политику выбора валидатора с указанным
// способом сортировки
func NewProposerPolicyByIdAndSortFunc(id ProposerPolicyId, by validator.ValidatorSortByFunc) *ProposerPolicy {
	return &ProposerPolicy{Id: id, By: by}
}

// Use устанавливает способ сортировки для данной политики выбора валидатора и сортирует список валидаторов
func (p *ProposerPolicy) Use(v validator.ValidatorSortByFunc) {
	p.By = v
	p.registry.SortValidators()
}

// RegisterValidatorSet устанавливает множество валидаторов для политики выборки лидера
func (p *ProposerPolicy) RegisterValidatorSet(valSet validator.ValidatorSet) {
	p.registry = valSet
}

// ClearRegistry removes any ValidatorSet from the ProposerPolicy registry
func (p *ProposerPolicy) ClearRegistry() {
	p.registry = nil
}

// Config описывает конфигурацию консенсуса
type Config struct {
	// минимально необходимая разница между временными метками блоков
	BlockPeriod uint64 `toml:",omitempty"`
	// базовый таймаут для одного раунда
	RequestTimeout uint64 `toml:",omitempty"`
	// максимальная разница между временной меткой блока и системным временем
	// после которого блок считается "из будущего" и не будет принят
	AllowedFutureBlockTime uint64 `toml:",omitempty"`
	// список валидаторов
	Validators []common.Address `toml:",omitempty"`
}

// конфиг по умолчанию
var DefaultConfig = &Config{
	RequestTimeout:         10000,
	BlockPeriod:            5,
	AllowedFutureBlockTime: 0,
}
