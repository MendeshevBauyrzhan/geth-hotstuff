package crypto

import (
	"fmt"

	blst "github.com/supranational/blst/bindings/go"
)

// Signable интерфейс типа который может быть подписан
// методом Sign() из CryptoProvider
type Signable interface {
	// Domain возвращает пространство подписей для данного сообщения
	Domain() Domain
	// BytesForSign сериализуют сообщение для подписания
	BytesForSign() []byte
}

// Signature интерфейс подписи
type Signature interface {
	Bytes() []byte
}

// Key интерфейс ключа (секретного или публичного)
type Key interface {
	Bytes() []byte
}

// CryptoPrivder интерфейс схемы подписания с возможностями агрегации подписей
type CryptoProvider interface {
	Sign(msg Signable, sk Key) (Signature, error)
	Verify(msg Signable, sig Signature, pk Key) (bool, error)
	Aggregate(sigs ...Signature) (Signature, error)
	AggregateVerify(msg Signable, sigs Signature, pks []Key) (bool, error)
}

// BLS реализация BLS подписания и агрегации
type BLS struct {
}

// Sign подписывает сообщение секретным ключом.
func (b *BLS) Sign(msg Signable, sk Key) (Signature, error) {
	// Извлечение домена
	dst := []byte(msg.Domain().toDST())
	// Извлечение секретного ключа
	_sk, ok := sk.(*SecretKey)
	if !ok {
		return nil, fmt.Errorf("invalid secret key")
	}
	// Извлечение сообщения
	_msg := msg.BytesForSign()
	// Подпись
	sig := new(blst.P2Affine).Sign(_sk.sk, _msg, dst)
	return &P2Affine{sig}, nil
}

// Verify верифицирует подпись публичным ключом.
func (b *BLS) Verify(msg Signable, sig Signature, pk Key) (bool, error) {
	// Извлечение домена
	dst := []byte(msg.Domain().toDST())
	// Извлечение публичного ключа
	_pk, ok := pk.(*PublicKey)
	if !ok {
		return false, fmt.Errorf("invalid secret key")
	}
	// Извлечение сообщения
	_msg := msg.BytesForSign()
	// Извлечение подписи
	_sig, ok := sig.(*P2Affine)
	if !ok {
		return false, fmt.Errorf("invalid signature")
	}
	// Верификация подписи
	if !_sig.sig.Verify(true, _pk.pk, true, _msg, dst) {
		return false, fmt.Errorf("incorrect signature")
	}
	return true, nil
}

// Aggregate производит аггрегацию подписей
func (b *BLS) Aggregate(sigs ...Signature) (Signature, error) {
	// Преобразование в срез *blst.P2Affine
	p2Affines := make([]*blst.P2Affine, len(sigs))
	for i, sig := range sigs {
		_sig, ok := sig.(*P2Affine)
		if !ok {
			return nil, fmt.Errorf("invalid signature")
		}
		p2Affines[i] = _sig.sig
	}
	// Аггрегация
	aggregate := new(blst.P2Aggregate)
	if !aggregate.Aggregate(p2Affines, true) {
		return nil, fmt.Errorf("incorrect aggregate")
	}
	return &P2Affine{aggregate.ToAffine()}, nil
}

func (b *BLS) AggregateVerify(msg Signable, sig Signature, pks []Key) (bool, error) {
	// Извлечение домена
	dst := []byte(msg.Domain().toDST())
	// Извлечение сообщения
	_msg := msg.BytesForSign()
	// Извлечение подписи
	_sig, ok := sig.(*P2Affine)
	if !ok {
		return false, fmt.Errorf("invalid aggregate")
	}
	// Извлечение публичных ключей
	_pks := make([]*blst.P1Affine, len(pks))
	for i, pk := range pks {
		_pk, ok := pk.(*PublicKey)
		if !ok {
			return false, fmt.Errorf("invalid public key")
		}
		_pks[i] = _pk.pk
	}
	// Проверяем агрегированную подпись на соответствие набору ключей и сообщений
	return _sig.sig.FastAggregateVerify(
		true, // проверить саму агрегированную подпись
		_pks, // срез публичных ключей (P1Affine)
		_msg, // срез сообщений
		dst,  // DST
	), nil
}

// SecretKey секретный ключ BLS. Реализует интерфейс Key.
type SecretKey struct {
	sk *blst.SecretKey
}

// PublicKey публичный ключ BLS. Реализует интерфейс Key.
type PublicKey struct {
	pk *blst.P1Affine
}

// P2Affine подпись BLS. Реализует интерфейс Signature.
type P2Affine struct {
	sig *blst.P2Affine
}

// Bytes сериализует подпись.
func (pk PublicKey) Bytes() []byte {
	return pk.pk.Serialize()
}

// String преобразует в строку сериализовнную подпись.
func (pk *PublicKey) String() (string, error) {
	return string(pk.pk.Serialize()), nil
}

func (pk *PublicKey) Equals(pk2 PublicKey) bool {
	if pk.pk.Equals(pk2.pk) {
		return true
	}
	return false
}

func ZeroPublicKey() PublicKey {
	return PublicKey{}
}

// Bytes сериализует секретный ключ.
func (sk *SecretKey) Bytes() []byte {
	return sk.sk.Serialize()
}

// Bytes сериализует подпись.
func (sig *P2Affine) Bytes() []byte {
	return sig.sig.Serialize()
}
