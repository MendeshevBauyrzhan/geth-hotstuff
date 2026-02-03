package core

import "github.com/ethereum/go-ethereum/common"

// Pacemaker интерфейс ядра протокола HotStuff
type Pacemaker interface {
	// запуск протокола
	Start() error
	// остановка протокола
	Stop() error
	// проверяет является ли узел валидатором
	IsProposer() bool
	// проверяет то что заданный хэш блока это хэш того блока который предлагает
	// узел который является валидатором в данный момент
	IsCurrentProposal(blockHash common.Hash) bool
}
