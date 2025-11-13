package ipc

import (
	"math/big"
)

// SignDataRequest 签名数据请求
type SignDataRequest struct {
	Data []byte `json:"data"`
}

// SignDataResponse 签名数据响应
type SignDataResponse struct {
	Signature []byte `json:"signature"`
	Error     string `json:"error,omitempty"`
}

// GetAddressRequest 获取地址请求
type GetAddressRequest struct {
	Network string `json:"network"` // "eth", "tron", "cosmos", "coseth"
}

// GetAddressResponse 获取地址响应
type GetAddressResponse struct {
	Address string `json:"address"`
	Error   string `json:"error,omitempty"`
}

// GetPublicKeyRequest 获取公钥请求
type GetPublicKeyRequest struct {
	Network string `json:"network"` // "eth", "tron", "cosmos", "coseth"
}

// GetPublicKeyResponse 获取公钥响应
type GetPublicKeyResponse struct {
	PublicKey []byte `json:"public_key"`
	Error     string `json:"error,omitempty"`
}

// SignEthTxRequest 签名以太坊交易请求
type SignEthTxRequest struct {
	TxData  []byte `json:"tx_data"`  // RLP 编码的交易数据
	ChainID string `json:"chain_id"` // 链 ID (big.Int 的字符串表示)
}

// SignEthTxResponse 签名以太坊交易响应
type SignEthTxResponse struct {
	SignedTxData []byte `json:"signed_tx_data"` // RLP 编码的已签名交易
	Error        string `json:"error,omitempty"`
}

// SignEthDataRequest 签名以太坊数据请求
type SignEthDataRequest struct {
	Data []byte `json:"data"`
}

// SignEthDataResponse 签名以太坊数据响应
type SignEthDataResponse struct {
	Signature []byte `json:"signature"`
	Error     string `json:"error,omitempty"`
}

// SignTronTxRequest 签名 Tron 交易请求
type SignTronTxRequest struct {
	TxData []byte `json:"tx_data"` // Protobuf 编码的交易数据
}

// SignTronTxResponse 签名 Tron 交易响应
type SignTronTxResponse struct {
	SignedTxData []byte `json:"signed_tx_data"` // Protobuf 编码的已签名交易
	Error        string `json:"error,omitempty"`
}

// SignTronDataRequest 签名 Tron 数据请求
type SignTronDataRequest struct {
	Data []byte `json:"data"`
}

// SignTronDataResponse 签名 Tron 数据响应
type SignTronDataResponse struct {
	Signature []byte `json:"signature"`
	Error     string `json:"error,omitempty"`
}

// SignCosmosTxRequest 签名 Cosmos 交易请求
type SignCosmosTxRequest struct {
	Data []byte `json:"data"`
}

// SignCosmosTxResponse 签名 Cosmos 交易响应
type SignCosmosTxResponse struct {
	Signature []byte `json:"signature"`
	Error     string `json:"error,omitempty"`
}

// SignCosmosDataRequest 签名 Cosmos 数据请求
type SignCosmosDataRequest struct {
	Data []byte `json:"data"`
}

// SignCosmosDataResponse 签名 Cosmos 数据响应
type SignCosmosDataResponse struct {
	Signature []byte `json:"signature"`
	Error     string `json:"error,omitempty"`
}

// SignCosethTxRequest 签名 Coseth 交易请求
type SignCosethTxRequest struct {
	Data []byte `json:"data"` // SignDoc 的 protobuf 编码
}

// SignCosethTxResponse 签名 Coseth 交易响应
type SignCosethTxResponse struct {
	Signature []byte `json:"signature"`
	Error     string `json:"error,omitempty"`
}

// SignCosethDataRequest 签名 Coseth 数据请求
type SignCosethDataRequest struct {
	Data []byte `json:"data"`
}

// SignCosethDataResponse 签名 Coseth 数据响应
type SignCosethDataResponse struct {
	Signature []byte `json:"signature"`
	Error     string `json:"error,omitempty"`
}

// BigIntToString 将 big.Int 转换为字符串
func BigIntToString(n *big.Int) string {
	if n == nil {
		return ""
	}
	return n.String()
}

// StringToBigInt 将字符串转换为 big.Int
func StringToBigInt(s string) (*big.Int, bool) {
	n := new(big.Int)
	_, ok := n.SetString(s, 10)
	return n, ok
}
