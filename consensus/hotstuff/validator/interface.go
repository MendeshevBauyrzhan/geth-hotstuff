package validator

import (
	"bytes"
	"sort"
	"strings"

	"github.com/ethereum/go-ethereum/consensus/hotstuff/crypto"
)

// Validator интерфейс валидатора блоков
type Validator interface {
	Address() *crypto.PublicKey
	String() string
}

// Validators это список валидаторов сети
type Validators []Validator

// validatorSorter сортировщик валидаторов
type validatorSorter struct {
	validators Validators
	by         ValidatorSortByFunc
}

// Len возвращает количество валидаторов в сортировщике
func (vs validatorSorter) Len() int {
	return len(vs.validators)
}

// Swap меняет местами валидаторов в сортировщике
func (vs validatorSorter) Swap(i, j int) {
	vs.validators[i], vs.validators[j] = vs.validators[j], vs.validators[i]
}

// Less функция сравнения валидаторов
func (vs validatorSorter) Less(i, j int) bool {
	return vs.by(vs.validators[i], vs.validators[j])
}

// ValidatorSortByFunc функция сортровки валидаторов
type ValidatorSortByFunc func(v1 Validator, v2 Validator) bool

// ValidatorSortByString лексиграфическое сравнение валидаторов
func ValidatorSortByString() ValidatorSortByFunc {
	return func(v1 Validator, v2 Validator) bool {
		return strings.Compare(v1.String(), v2.String()) < 0
	}
}

// ValidatorSortByByte побайтовое сравнение валидаторов
func ValidatorSortByByte() ValidatorSortByFunc {
	return func(v1 Validator, v2 Validator) bool {
		return bytes.Compare(v1.Address().Bytes(), v2.Address().Bytes()) < 0
	}
}

// Sort получает тип функции сравнения (лексиграфическое или побайтовое)
// и выполняет сортировку списка валидаторов
func (by ValidatorSortByFunc) Sort(validators []Validator) {
	v := &validatorSorter{
		validators: validators,
		by:         by,
	}
	sort.Sort(v)
}

// ValidatorSet описывает множество валидаторов
type ValidatorSet interface {
	// CalcProposer вычисляет лидера раунда из списка валидаторов
	CalcProposer(lastProposer *crypto.PublicKey, round uint64)
	// Size возвращает количество валидаторов
	Size() int
	// List возвращает количество валидаторов в множестве
	List() []Validator
	// GetByIndex возвращает валидатора по индексу
	GetByIndex(i uint64) Validator
	// GetByAddress возвращает валидатора по адресу
	GetByAddress(address *crypto.PublicKey) (int, Validator)
	// GetProposer возвращает лидера текущего раунда (относительно состояния консенсуса)
	GetProposer() Validator
	// IsProposer проверяет является ли этот адрес лидером в текущем раунде
	IsProposer(address *crypto.PublicKey) bool
	// AddValidator добавляет валидатора в множество валидаторов
	AddValidator(address *crypto.PublicKey) bool
	// RemoveValidator удаляет валидатора из множества валидаторов
	RemoveValidator(address *crypto.PublicKey) bool
	// Copy копирует множество валидаторов
	Copy() ValidatorSet
	// Police возвращает используемую политику выборки лидера
	Policy() ProposerPolicy
	// SortValidators сортирует список валидаторов
	SortValidators()
}

// ProposalSelector тип функции выполняющую формирование блока по определенной стратегии
type ProposalSelector func(ValidatorSet, *crypto.PublicKey, uint64) Validator
