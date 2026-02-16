package common

type RawValidator struct {
	Address   string `toml:"address"`
	BLSPubKey string `toml:"bls_pubkey"`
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
	Validators      []RawValidator `toml:",omitempty"`
	MinTimeout      uint64         `toml:",omitempty"`
	MaxTimeoutCount uint64         `toml:",omitempty"`
	DeltaTimeout    uint64         `toml:",omitempty"`
}

// конфиг по умолчанию
var DefaultConfig = &Config{
	RequestTimeout:         10000,
	BlockPeriod:            5,
	AllowedFutureBlockTime: 0,
}
