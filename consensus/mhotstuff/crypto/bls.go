package crypto

import (
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/rlp"
	blst "github.com/supranational/blst/bindings/go"
	"github.com/tyler-smith/go-bip39"
	"golang.org/x/crypto/sha3"
)

// BLS implements the BLS signing scheme.
type BLS struct {
}

// DeriveBLSKeyFromMnemonic derives a secret key from a wallet seed phrase.
func DeriveBLSKeyFromMnemonic(mnemonic string) (*blst.SecretKey, error) {
	// get seed from mnemonic (BIP39)
	seed := bip39.NewSeed(mnemonic, "")

	sk := blst.KeyGen(seed)
	if sk == nil {
		return nil, errors.New("failed to generate BLS key")
	}

	return sk, nil
}

// SecretKey is a BLS secret key.
type SecretKey struct {
	Sk *blst.SecretKey
}

// PublicKey is a BLS public key.
type PublicKey struct {
	pk *blst.P1Affine
}

// P2Affine is a BLS signature.
type P2Affine struct {
	Signature *blst.P2Affine
}

// P2Aggregate is a BLS aggregate.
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

func (sk *SecretKey) Compress() ([]byte, error) {
	return nil, nil
}

func (sk *SecretKey) Uncompress(bytes []byte) error {
	return nil
}

// DerivePublicKeyFromString derives a public key from a hex string.
func DerivePublicKeyFromString(key string) (PublicKey, error) {
	// remove prefix
	key = strings.TrimPrefix(key, "0x")
	// decode from hex
	keyBin, err := hex.DecodeString(key)
	if err != nil {
		return PublicKey{}, err
	}
	if len(keyBin) != 48 {
		return PublicKey{}, fmt.Errorf("Length of public key must be 48 bytes!")
	}
	p1affine := new(blst.P1Affine).Uncompress(keyBin)
	return PublicKey{p1affine}, nil
}

// DeriveSecretKeyFromString derives a secret key from a hex string.
func DeriveSecretKeyFromString(key string) (SecretKey, error) {
	// remove prefix
	key = strings.TrimPrefix(key, "0x")
	// decode from hex
	keyBin, err := hex.DecodeString(key)
	if err != nil {
		return SecretKey{}, err
	}
	if len(keyBin) != 32 {
		return SecretKey{}, fmt.Errorf("Length of private key must be 32 bytes!")
	}
	sk := new(blst.SecretKey).FromBEndian(keyBin)
	return SecretKey{sk}, nil
}

// Sign signs a message with the secret key.
func (b BLS) Sign(msg Crypter, sk Key) (Signature, error) {
	// extract domain
	dst := []byte(msg.Domain().ToDst())
	// extract secret key
	_sk, ok := sk.(*SecretKey)
	if !ok {
		return nil, fmt.Errorf("invalid secret key")
	}
	// extract message
	_msg, err := msg.BytesForCrypter()
	if err != nil {
		return nil, fmt.Errorf("failed to get message bytes: %w", err)
	}
	// Sign
	sig := new(blst.P2Affine).Sign(_sk.Sk, _msg, dst)
	return &P2Affine{sig}, nil
}

// Verify verifies the signature with the public key.
func (b BLS) Verify(msg Crypter, sig Signature, pk Key) (bool, error) {
	// extract domain
	dst := []byte(msg.Domain().ToDst())
	// extract public key
	_pk, ok := pk.(*PublicKey)
	if !ok {
		return false, fmt.Errorf("invalid public key")
	}
	// extract message
	_msg, err := msg.BytesForCrypter()
	if err != nil {
		return false, fmt.Errorf("failed to get message bytes: %w", err)
	}
	// extract signature
	_sig, ok := sig.(*P2Affine)
	if !ok {
		return false, fmt.Errorf("invalid signature")
	}
	// verify signature
	if !_sig.Signature.Verify(true, _pk.pk, true, _msg, dst) {
		return false, nil
	}
	return true, nil
}

// Aggregate adds a signature to the aggregate.
func (b BLS) Aggregate(aggregate Signature, sig Signature) error {
	// extract aggregate
	aggr, ok := aggregate.(*P2Aggregate)
	if !ok {
		return fmt.Errorf("invalid aggregate type")
	}
	// extract signature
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

// AggregateVerify verifies an aggregated signature.
func (b BLS) AggregateVerify(msg Crypter, sig Signature, pks ...Key) (bool, error) {
	// extract domain
	dst := []byte(msg.Domain().ToDst())
	// extract message
	_msg, err := msg.BytesForCrypter()
	if err != nil {
		return false, fmt.Errorf("failed to get message bytes: %w", err)
	}
	// extract signature
	_sig, ok := sig.(*P2Affine)
	if !ok {
		return false, fmt.Errorf("invalid aggregate signature")
	}
	// extract public keys
	_pks := make([]*blst.P1Affine, len(pks))
	for i, pk := range pks {
		_pk, ok := pk.(*PublicKey)
		if !ok {
			return false, fmt.Errorf("invalid public key")
		}
		_pks[i] = _pk.pk
	}
	// Verify the aggregated signature
	return _sig.Signature.FastAggregateVerify(false, _pks, _msg, dst), nil
}

// RLPHash hashes a message in RLP format.
func RLPHash(v interface{}) (h common.Hash) {
	hasher := sha3.NewLegacyKeccak256()
	rlp.Encode(hasher, v)
	hasher.Sum(h[:0])
	return h
}
