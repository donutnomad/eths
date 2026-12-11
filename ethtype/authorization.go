package ethtype

import (
	"fmt"
	"math"

	"github.com/donutnomad/eths/common"
	"github.com/donutnomad/eths/common/hexutil"
	ethTypes "github.com/ethereum/go-ethereum/core/types"
	"github.com/holiman/uint256"
)

// SetCodeAuthorization is an EIP-7702 authorization tuple.
//
// It is our own type instead of an alias of go-ethereum's because geth's JSON
// decoder rejects yParity > 1, while such authorizations are valid on chain:
// EIP-7702 only skips them during execution, the transaction is still included
// (e.g. Polygon block 97443610 carries one with yParity 0x1c). Rejecting them
// makes whole blocks undecodable. yParity is kept as-is (up to the uint8 range
// of the RLP encoding) so that re-encoding yields the on-chain bytes and hash.
//
// The field layout is identical to go-ethereum's type, so the two convert
// directly; see ToGeth / FromGethAuthorization.
type SetCodeAuthorization struct {
	ChainID uint256.Int    `json:"chainId" gencodec:"required"`
	Address common.Address `json:"address" gencodec:"required"`
	Nonce   uint64         `json:"nonce" gencodec:"required"`
	V       uint8          `json:"yParity" gencodec:"required"`
	R       uint256.Int    `json:"r" gencodec:"required"`
	S       uint256.Int    `json:"s" gencodec:"required"`
}

// field type overrides for gencodec
type authorizationMarshaling struct {
	ChainID hexutil.U256
	Nonce   hexutil.Uint64
	V       yParityJSON
	R       hexutil.U256
	S       hexutil.U256
}

// yParityJSON accepts any value that fits the uint8 y_parity of the RLP
// encoding. Plain hexutil.Uint64 would silently truncate larger values.
type yParityJSON uint8

func (y yParityJSON) MarshalText() ([]byte, error) {
	return hexutil.Uint64(y).MarshalText()
}

func (y *yParityJSON) UnmarshalJSON(input []byte) error {
	var v hexutil.Uint64
	if err := v.UnmarshalJSON(input); err != nil {
		return err
	}
	if v > math.MaxUint8 {
		return fmt.Errorf("'yParity' field must fit in uint8, got %d", uint64(v))
	}
	*y = yParityJSON(v)
	return nil
}

// ToGeth converts to go-ethereum's SetCodeAuthorization.
func (a SetCodeAuthorization) ToGeth() ethTypes.SetCodeAuthorization {
	return ethTypes.SetCodeAuthorization(a)
}

// FromGethAuthorization converts from go-ethereum's SetCodeAuthorization.
func FromGethAuthorization(a ethTypes.SetCodeAuthorization) SetCodeAuthorization {
	return SetCodeAuthorization(a)
}

// ToGethAuthorizations converts a list to go-ethereum's type. nil stays nil.
func ToGethAuthorizations(list []SetCodeAuthorization) []ethTypes.SetCodeAuthorization {
	if list == nil {
		return nil
	}
	out := make([]ethTypes.SetCodeAuthorization, len(list))
	for i, a := range list {
		out[i] = a.ToGeth()
	}
	return out
}

// FromGethAuthorizations converts a list from go-ethereum's type. nil stays nil.
func FromGethAuthorizations(list []ethTypes.SetCodeAuthorization) []SetCodeAuthorization {
	if list == nil {
		return nil
	}
	out := make([]SetCodeAuthorization, len(list))
	for i, a := range list {
		out[i] = FromGethAuthorization(a)
	}
	return out
}

// SigHash returns the hash the authorization is signed over.
func (a *SetCodeAuthorization) SigHash() common.Hash {
	g := a.ToGeth()
	return g.SigHash()
}

// Authority recovers the authorizing account. An authorization whose yParity
// is not 0 or 1 is invalid per EIP-7702 (skipped during execution), so it
// returns an error rather than an address.
func (a *SetCodeAuthorization) Authority() (common.Address, error) {
	if a.V > 1 {
		return common.Address{}, ethTypes.ErrInvalidSig
	}
	g := a.ToGeth()
	return g.Authority()
}
