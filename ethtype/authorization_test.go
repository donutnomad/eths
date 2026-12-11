package ethtype

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/donutnomad/eths/common"
	ethTypes "github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/holiman/uint256"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Polygon (chain 137) block 97443610 contains tx 0xcc2e90b18c... whose single
// authorization has yParity 0x1c. Block 97443609 contains a 7702 tx with
// yParity 0x0. Both fixtures are trimmed eth_getBlockByNumber(..., true)
// results: two ordinary txs plus the 7702 tx, kept byte-for-byte.
const (
	fixtureBadYParity  = "testdata/polygon_97443610.json"
	fixtureGoodYParity = "testdata/polygon_97443609.json"
	badYParityTxHash   = "0xcc2e90b18cfd6d9d0261750746389a53d01476fe94ebf857f9cfde5938736e79"
)

func loadBlock(t *testing.T, path string) (*Block, []byte) {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	var block Block
	require.NoError(t, json.Unmarshal(raw, &block))
	return &block, raw
}

func setCodeTxs(block *Block) []*Tx {
	var out []*Tx
	for _, tx := range block.Transactions {
		if tx.Type == ethTypes.SetCodeTxType {
			out = append(out, tx)
		}
	}
	return out
}

// rebuildSetCodeTx re-encodes a decoded 7702 tx through go-ethereum so its
// hash can be compared with the node-reported one.
func rebuildSetCodeTx(t *testing.T, tx *Tx) *ethTypes.Transaction {
	t.Helper()
	require.NotNil(t, tx.To)
	return ethTypes.NewTx(&ethTypes.SetCodeTx{
		ChainID:    uint256.MustFromBig(tx.ChainID),
		Nonce:      tx.Nonce,
		GasTipCap:  uint256.MustFromBig(tx.MaxPriorityFeePerGas),
		GasFeeCap:  uint256.MustFromBig(tx.MaxFeePerGas),
		Gas:        tx.Gas,
		To:         common.Address(*tx.To),
		Value:      uint256.MustFromBig(tx.Value),
		Data:       tx.Input,
		AccessList: tx.AccessList,
		AuthList:   ToGethAuthorizations(tx.AuthorizationList),
		V:          uint256.MustFromBig(tx.V),
		R:          uint256.MustFromBig(tx.R),
		S:          uint256.MustFromBig(tx.S),
	})
}

func TestBlockWithYParityAbove1Decodes(t *testing.T) {
	block, _ := loadBlock(t, fixtureBadYParity)
	require.Len(t, block.Transactions, 3)

	txs := setCodeTxs(block)
	require.Len(t, txs, 1)
	tx := txs[0]
	assert.Equal(t, badYParityTxHash, tx.Hash.Hex())
	require.Len(t, tx.AuthorizationList, 1)
	auth := tx.AuthorizationList[0]
	assert.Equal(t, uint8(0x1c), auth.V)
	assert.Equal(t, uint64(9), auth.Nonce)
	assert.Equal(t, common.HexToAddress("0x8012bc19a2e2f3f80c31d2ce406bba7c0712f389"), auth.Address)

	// The on-chain RLP carries y_parity 28 verbatim; any normalisation would
	// change the hash.
	assert.Equal(t, badYParityTxHash, rebuildSetCodeTx(t, tx).Hash().Hex())
}

func TestBlockWithValidYParityUnchanged(t *testing.T) {
	block, raw := loadBlock(t, fixtureGoodYParity)
	require.Len(t, block.Transactions, 3)

	txs := setCodeTxs(block)
	require.Len(t, txs, 1)
	require.Len(t, txs[0].AuthorizationList, 1)
	assert.Equal(t, uint8(0), txs[0].AuthorizationList[0].V)
	assert.Equal(t, txs[0].Hash.Hex(), rebuildSetCodeTx(t, txs[0]).Hash().Hex())

	// Decoding the same JSON through go-ethereum's type must give the same tuples.
	var gethView struct {
		Transactions []struct {
			AuthorizationList []ethTypes.SetCodeAuthorization `json:"authorizationList"`
		} `json:"transactions"`
	}
	require.NoError(t, json.Unmarshal(raw, &gethView))
	assert.Equal(t, gethView.Transactions[2].AuthorizationList, ToGethAuthorizations(txs[0].AuthorizationList))
}

func TestTamperedSetCodeTxHashMismatch(t *testing.T) {
	block, _ := loadBlock(t, fixtureBadYParity)
	tx := setCodeTxs(block)[0]
	tx.AuthorizationList[0].V = 27
	assert.NotEqual(t, badYParityTxHash, rebuildSetCodeTx(t, tx).Hash().Hex())
}

func TestBlockJSONRoundTripKeepsYParity(t *testing.T) {
	block, _ := loadBlock(t, fixtureBadYParity)
	encoded, err := json.Marshal(block)
	require.NoError(t, err)

	var decoded Block
	require.NoError(t, json.Unmarshal(encoded, &decoded))
	// An empty accessList is dropped by omitempty on encode, so compare the
	// fields this test is about rather than the whole tx.
	require.Len(t, decoded.Transactions, len(block.Transactions))
	for i := range block.Transactions {
		assert.Equal(t, block.Transactions[i].Hash, decoded.Transactions[i].Hash)
		assert.Equal(t, block.Transactions[i].AuthorizationList, decoded.Transactions[i].AuthorizationList)
	}
	tx := setCodeTxs(&decoded)[0]
	assert.Equal(t, uint8(0x1c), tx.AuthorizationList[0].V)
	assert.Equal(t, badYParityTxHash, rebuildSetCodeTx(t, tx).Hash().Hex())

	var detail TxDetail
	detailJSON, err := json.Marshal(TxDetail{Tx: *tx})
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(detailJSON, &detail))
	assert.Equal(t, tx.AuthorizationList, detail.AuthorizationList)
}

func sampleAuthorization(v uint8) SetCodeAuthorization {
	return SetCodeAuthorization{
		ChainID: *uint256.NewInt(137),
		Address: common.HexToAddress("0x8012bc19a2e2f3f80c31d2ce406bba7c0712f389"),
		Nonce:   9,
		V:       v,
		R:       *uint256.MustFromHex("0x2614cc053366ba29700557e832ac46dda75338ee506c61d280fcc4889d345572"),
		S:       *uint256.MustFromHex("0x6d1d3c70d9d9e224cb1433f711466a247afdc573a78cdb38555e8058b91e6795"),
	}
}

func TestAuthorizationJSONMatchesGethForValidYParity(t *testing.T) {
	for _, v := range []uint8{0, 1} {
		ours, err := json.Marshal(sampleAuthorization(v))
		require.NoError(t, err)
		geth, err := json.Marshal(sampleAuthorization(v).ToGeth())
		require.NoError(t, err)
		assert.Equal(t, string(geth), string(ours))
	}
}

func TestAuthorizationJSONYParityRange(t *testing.T) {
	for _, v := range []uint8{0, 1, 27, 28, 255} {
		encoded, err := json.Marshal(sampleAuthorization(v))
		require.NoError(t, err)
		var decoded SetCodeAuthorization
		require.NoError(t, json.Unmarshal(encoded, &decoded))
		assert.Equal(t, sampleAuthorization(v), decoded)
	}

	var decoded SetCodeAuthorization
	err := json.Unmarshal([]byte(`{"chainId":"0x89","address":"0x8012bc19a2e2f3f80c31d2ce406bba7c0712f389","nonce":"0x9","yParity":"0x100","r":"0x1","s":"0x1"}`), &decoded)
	assert.Error(t, err)

	err = json.Unmarshal([]byte(`{"chainId":"0x89","address":"0x8012bc19a2e2f3f80c31d2ce406bba7c0712f389","nonce":"0x9","r":"0x1","s":"0x1"}`), &decoded)
	assert.Error(t, err)
}

func TestAuthorizationGethConversionAndRLPKeepV(t *testing.T) {
	auth := sampleAuthorization(28)
	assert.Equal(t, auth, FromGethAuthorization(auth.ToGeth()))
	assert.Nil(t, ToGethAuthorizations(nil))
	assert.Nil(t, FromGethAuthorizations(nil))

	to := common.HexToAddress("0x2a921acbe597ddb58e0e0cec608cd6ab2dbb8f4d")
	tx := ethTypes.NewTx(&ethTypes.SetCodeTx{
		ChainID:   uint256.NewInt(137),
		GasTipCap: uint256.NewInt(1),
		GasFeeCap: uint256.NewInt(1),
		Gas:       21000,
		To:        to,
		Value:     uint256.NewInt(0),
		AuthList:  ToGethAuthorizations([]SetCodeAuthorization{auth}),
		V:         uint256.NewInt(1),
		R:         uint256.NewInt(1),
		S:         uint256.NewInt(1),
	})
	bin, err := tx.MarshalBinary()
	require.NoError(t, err)
	var back ethTypes.Transaction
	require.NoError(t, back.UnmarshalBinary(bin))
	assert.Equal(t, []SetCodeAuthorization{auth}, FromGethAuthorizations(back.SetCodeAuthorizations()))
}

func TestAuthorityRejectsYParityAbove1(t *testing.T) {
	auth := sampleAuthorization(28)
	assert.NotPanics(t, func() {
		_, err := auth.Authority()
		assert.ErrorIs(t, err, ethTypes.ErrInvalidSig)
	})
}

func TestAuthorityRecoversSigner(t *testing.T) {
	key, err := crypto.GenerateKey()
	require.NoError(t, err)
	signed, err := ethTypes.SignSetCode(key, ethTypes.SetCodeAuthorization{
		ChainID: *uint256.NewInt(137),
		Address: common.HexToAddress("0x8012bc19a2e2f3f80c31d2ce406bba7c0712f389"),
		Nonce:   9,
	})
	require.NoError(t, err)

	auth := FromGethAuthorization(signed)
	got, err := auth.Authority()
	require.NoError(t, err)
	assert.Equal(t, crypto.PubkeyToAddress(key.PublicKey), got)
	assert.Equal(t, signed.SigHash(), auth.SigHash())
}
