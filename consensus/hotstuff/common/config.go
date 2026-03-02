package common

// RawValidator описывает TOML структуру информации о валидаторе.
// Валидатор имеет Ethereum адрес и привязанный к нему публичный ключ BLS.
type RawValidator struct {
	Address   string `toml:"address"`
	BLSPubKey string `toml:"bls_pubkey"`
}

// Config описывает конфигурацию протокола HotStuff.
type Config struct {
	// список валидаторов
	Validators []RawValidator `toml:",omitempty"`
	// минимальный таймаут раунда
	MinTimeout uint64 `toml:",omitempty"`
	// максимальный таймаут
	MaxTimeout uint64 `toml:",omitempty"`
	// прибавка времени на одного валидатора
	// (таймаут на раунд немного увеличивается с ростом количества валидаторов)
	DeltaTimeout uint64 `toml:",omitempty"`
}
