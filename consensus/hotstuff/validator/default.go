package validator

import (
	"github.com/ethereum/go-ethereum/consensus/hotstuff/crypto"
)

// defaultValidator описывает валидатора по умолчанию
type defaultValidator struct {
	address crypto.PublicKey
}

// Address возвращает адрес валидатора
func (val *defaultValidator) Address() *crypto.PublicKey {
	return &val.address
}

// String преобразует в строку адрес валидатора.
func (val *defaultValidator) String() string {
	str, _ := val.Address().String()
	return str
}

// ----------------------------------------------------------------------------

// defaultSet множество валидаторов по умолчанию
type defaultSet struct {
	// список валидаторов
	validators Validators
	// политика выбора лидера
	policy *ProposerPolicy
	// текущий валидатор
	proposer Validator
	// стратегия формирования блока
	selector ProposalSelector
}

// newDefaultSet возвращает множество валидаторов по умолчанию
func newDefaultSet(addrs []crypto.PublicKey, policy *ProposerPolicy) *defaultSet {
	valSet := &defaultSet{}
	valSet.policy = policy
	// множество валидаторов
	valSet.validators = make([]Validator, len(addrs))
	for i, addr := range addrs {
		valSet.validators[i] = New(addr)
	}

	valSet.SortValidators()
	// самый первый валидатор это узел в начале списка
	if valSet.Size() > 0 {
		valSet.proposer = valSet.GetByIndex(0)
	}
	// используем round-robin для выбора валидатора
	valSet.selector = roundRobinProposer
	//
	policy.RegisterValidatorSet(valSet)
	return valSet
}

// Size возвращает количество валидаторов в множестве
func (valSet *defaultSet) Size() int {
	return len(valSet.validators)
}

// List возвращает список валидаторов
func (valSet *defaultSet) List() []Validator {
	return valSet.validators
}

// GetByIndex получение валидатора по индексу
func (valSet *defaultSet) GetByIndex(i uint64) Validator {
	if i < uint64(valSet.Size()) {
		return valSet.validators[i]
	}
	return nil
}

// GetByAddress получение валидатора по адресу
func (valSet *defaultSet) GetByAddress(key *crypto.PublicKey) (int, Validator) {
	for i, val := range valSet.List() {
		if key.Equals(*val.Address()) {
			return i, val
		}
	}
	return -1, nil
}

// GetProposer получение текущего валидатора
func (valSet *defaultSet) GetProposer() Validator {
	return valSet.proposer
}

// IsProposer проверяет является ли указанный адрес
func (valSet *defaultSet) IsProposer(key *crypto.PublicKey) bool {
	_, val := valSet.GetByAddress(key)
	return valSet.GetProposer() == val
}

// CalcProposer вычисляет валидатора нового раунда
func (valSet *defaultSet) CalcProposer(lastProposer *crypto.PublicKey, round uint64) {
	// вызываем селектор функцию в ValidatorSet
	valSet.proposer = valSet.selector(valSet, lastProposer, round)
}

// SortValidators сортирует валидаторов согласно установленной функции сортировки
func (valSet *defaultSet) SortValidators() {
	valSet.Policy().By.Sort(valSet.validators)
}

// calcSeed вычисляет seed для round-robin
func calcSeed(valSet ValidatorSet, proposer *crypto.PublicKey, round uint64) uint64 {
	// начальное смещение
	offset := 0
	// получение позиция валидатора в списке
	if idx, val := valSet.GetByAddress(proposer); val != nil {
		offset = idx
	}
	// seed определяется как номер раунда + позиция валидатора в списке
	return uint64(offset) + round
}

// roundRobinProposer выбирает валидатора из множества по Round-Robin
func roundRobinProposer(valSet ValidatorSet, proposer *crypto.PublicKey, round uint64) Validator {
	// если множество пустое выходим
	if valSet.Size() == 0 {
		return nil
	}
	// вычисление seed
	seed := uint64(0)
	if proposer.Equals(crypto.ZeroPublicKey()) {
		seed = round
	} else {
		seed = calcSeed(valSet, proposer, round) + 1
	}
	// вычисление валидатора раунда
	pick := seed % uint64(valSet.Size())
	// возвращаем адрес узла по индексу
	return valSet.GetByIndex(pick)
}

// AddValidator добавляет валидатора в множество валидаторов
func (valSet *defaultSet) AddValidator(address *crypto.PublicKey) bool {
	for _, v := range valSet.validators {
		if v.Address().Equals(*address) {
			return false
		}
	}
	valSet.validators = append(valSet.validators, New(*address))
	// сортируем после добавления
	valSet.SortValidators()
	return true
}

// RemoveValidator удаление валидатора из множества
func (valSet *defaultSet) RemoveValidator(address *crypto.PublicKey) bool {
	for i, v := range valSet.validators {
		if v.Address() == address {
			valSet.validators = append(valSet.validators[:i], valSet.validators[i+1:]...)
			return true
		}
	}
	return false
}

// Copy копирует множество валидаторов
func (valSet *defaultSet) Copy() ValidatorSet {
	addresses := make([]crypto.PublicKey, 0, len(valSet.validators))
	for _, v := range valSet.validators {
		addresses = append(addresses, *v.Address())
	}
	return NewSet(addresses, valSet.policy)
}

// Policy возвращает используемую политику выбора лидера
func (valSet *defaultSet) Policy() ProposerPolicy { return *valSet.policy }
