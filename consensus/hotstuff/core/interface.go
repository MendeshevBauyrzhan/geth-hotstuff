package core

import "github.com/ethereum/go-ethereum/common"

// Core интерфейс ядра протокола HotStuff
type Core interface {
	// запуск протокола
	Start() error
	// остановка протокола
	Stop() error
	// проверяет то что узел является валидатором в данный момент
	IsProposer() bool
	// проверяет то что заданный хэш блока это хэш того блока который предлагает
	// узел который является валидатором в данный момент
	IsCurrentProposal(blockHash common.Hash) bool
}
