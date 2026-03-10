package crypto

import (
	"errors"
	"fmt"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/rlp"
	blst "github.com/supranational/blst/bindings/go"
	"github.com/tyler-smith/go-bip39"
	"golang.org/x/crypto/sha3"
)

// BLS реализация схемы подписания BLS.
type BLS struct {
}

// DeriveBLSKeyFromMnemonic выводит секретный ключ из сид-фразы кошелька.
func DeriveBLSKeyFromMnemonic(mnemonic string) (*blst.SecretKey, error) {
	// получаем seed из мнемоники (BIP39)
	seed := bip39.NewSeed(mnemonic, "")

	sk := blst.KeyGen(seed)
	if sk == nil {
		return nil, errors.New("failed to generate BLS key")
	}

	return sk, nil
}

// SecretKey секретный ключ BLS.
type SecretKey struct {
	sk *blst.SecretKey
}

func (sk *SecretKey) Compress() ([]byte, error) {
	return nil, nil
}

func (sk *SecretKey) Uncompress(bytes []byte) error {
	return nil
}

// PublicKey публичный ключ BLS.
type PublicKey struct {
	pk *blst.P1Affine
}

// P2Affine подпись BLS.
type P2Affine struct {
	Signature *blst.P2Affine
}

// P2Aggregate агрегат BLS.
type P2Aggregate struct {
	Aggregate *blst.P2Aggregate
}

func (aggr *P2Aggregate) Uncompress(in []byte) error {
	aggr.Aggregate.ToAffine().Uncompress(in)
	return nil
}

func (aggr *P2Aggregate) Compress() ([]byte, error) {
	return aggr.Aggregate.ToAffine().Compress(), nil
}

func (sig *P2Affine) Compress() ([]byte, error) {
	return sig.Signature.Compress(), nil
}

func (sig *P2Affine) Uncompress(in []byte) error {
	sig.Signature.Uncompress(in)
	return nil
}

func (pk *PublicKey) Compress() ([]byte, error) {
	return pk.pk.Compress(), nil
}

func (pk *PublicKey) Uncompress(in []byte) error {
	pk.pk.Uncompress(in)
	return nil
}

// Sign подписывает сообщение секретным ключом.
func (b BLS) Sign(msg Crypter, sk Key) (Signature, error) {
	// извлечение домена
	dst := []byte(msg.Domain().ToDst())
	// извлечение секретного ключа
	_sk, ok := sk.(*SecretKey)
	if !ok {
		return nil, fmt.Errorf("invalid secret key")
	}
	// извлечение сообщения
	_msg, err := msg.BytesForCrypter()
	if err != nil {
		return nil, fmt.Errorf("failed to get message bytes: %w", err)
	}
	// Подпись
	sig := new(blst.P2Affine).Sign(_sk.sk, _msg, dst)
	return &P2Affine{sig}, nil
}

// Verify верифицирует подпись публичным ключом.
func (b BLS) Verify(msg Crypter, sig Signature, pk Key) (bool, error) {
	// извлечение домена
	dst := []byte(msg.Domain().ToDst())
	// извлечение публичного ключа
	_pk, ok := pk.(*PublicKey)
	if !ok {
		return false, fmt.Errorf("invalid public key")
	}
	// извлечение сообщения
	_msg, err := msg.BytesForCrypter()
	if err != nil {
		return false, fmt.Errorf("failed to get message bytes: %w", err)
	}
	// извлечение подписи
	_sig, ok := sig.(*P2Affine)
	if !ok {
		return false, fmt.Errorf("invalid signature")
	}
	// верификация подписи
	if !_sig.Signature.Verify(true, _pk.pk, true, _msg, dst) {
		return false, nil
	}
	return true, nil
}

// Aggregate добавляет подпись к агрегату.
func (b BLS) Aggregate(aggregate Signature, sig Signature) error {
	// извлечение агрегата
	aggr, ok := aggregate.(*P2Aggregate)
	if !ok {
		return fmt.Errorf("invalid aggregate type")
	}
	// извлечение подписи
	src, ok := sig.(*P2Affine)
	if !ok {
		return fmt.Errorf("invalid signature type")
	}

	if aggr.Aggregate == nil {
		aggr.Aggregate = new(blst.P2Aggregate)
	}

	if !aggr.Aggregate.Add(src.Signature, false) {
		return fmt.Errorf("failed to add signature to aggregate")
	}
	return nil
}

// AggregateVerify проверяет агрегированную подпись.
func (b BLS) AggregateVerify(msg Crypter, sig Signature, pks ...Key) (bool, error) {
	// извлечение домена
	dst := []byte(msg.Domain().ToDst())
	// извлечение сообщения
	_msg, err := msg.BytesForCrypter()
	if err != nil {
		return false, fmt.Errorf("failed to get message bytes: %w", err)
	}
	// извлечение подписи
	_sig, ok := sig.(*P2Affine)
	if !ok {
		return false, fmt.Errorf("invalid aggregate signature")
	}
	// извлечение публичных ключей
	_pks := make([]*blst.P1Affine, len(pks))
	for i, pk := range pks {
		_pk, ok := pk.(*PublicKey)
		if !ok {
			return false, fmt.Errorf("invalid public key")
		}
		_pks[i] = _pk.pk
	}
	// Проверяем агрегированную подпись
	return _sig.Signature.FastAggregateVerify(false, _pks, _msg, dst), nil
}

// RLPHash функция хэширует сообщение в формате RLP
func RLPHash(v interface{}) (h common.Hash) {
	hasher := sha3.NewLegacyKeccak256()
	rlp.Encode(hasher, v)
	hasher.Sum(h[:0])
	return h
}
