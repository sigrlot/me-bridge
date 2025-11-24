package ipc

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"os"
	"sync"

	cosmostx "github.com/cosmos/cosmos-sdk/types/tx"
	ethtypes "github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/rlp"
	troncore "github.com/fbsobreira/gotron-sdk/pkg/proto/core"
	gogoproto "github.com/gogo/protobuf/proto"
	"github.com/st-chain/me-bridge/log"
	"github.com/st-chain/me-bridge/signer"
	"google.golang.org/protobuf/proto"
)

// Server IPC 签名服务器
type Server struct {
	signer   interface{} // 签名器实例，支持 ETHSigner, TronSigner, CosmosSigner, CosethSigner
	listener net.Listener
	logger   log.Logger
	wg       sync.WaitGroup
	quit     chan struct{}
}

// NewServer 创建新的 IPC 服务器
func NewServer(socketPath string, signerInstance interface{}) (*Server, error) {
	// 删除已存在的 socket 文件
	if err := os.RemoveAll(socketPath); err != nil {
		return nil, fmt.Errorf("failed to remove existing socket: %w", err)
	}

	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		return nil, fmt.Errorf("failed to listen on socket %s: %w", socketPath, err)
	}

	return &Server{
		signer:   signerInstance,
		listener: listener,
		logger:   *log.WithComponent("IPCServer"),
		quit:     make(chan struct{}),
	}, nil
}

// Start 启动 IPC 服务器
func (s *Server) Start() error {
	s.logger.Info("IPC server starting", map[string]any{"address": s.listener.Addr().String()})

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		for {
			select {
			case <-s.quit:
				return
			default:
			}

			conn, err := s.listener.Accept()
			if err != nil {
				select {
				case <-s.quit:
					return
				default:
					s.logger.Error("failed to accept connection", map[string]any{"error": err.Error()})
					continue
				}
			}

			s.wg.Add(1)
			go s.handleConnection(conn)
		}
	}()

	return nil
}

// Stop 停止 IPC 服务器
func (s *Server) Stop() error {
	close(s.quit)
	if err := s.listener.Close(); err != nil {
		return fmt.Errorf("failed to close listener: %w", err)
	}
	s.wg.Wait()
	return nil
}

// handleConnection 处理单个连接
func (s *Server) handleConnection(conn net.Conn) {
	defer s.wg.Done()
	defer conn.Close()

	decoder := json.NewDecoder(conn)
	encoder := json.NewEncoder(conn)

	for {
		var msg map[string]interface{}
		if err := decoder.Decode(&msg); err != nil {
			if err != io.EOF {
				s.logger.Error("failed to decode message", map[string]any{"error": err.Error()})
			}
			return
		}

		method, ok := msg["method"].(string)
		if !ok {
			s.sendError(encoder, "invalid method")
			continue
		}

		params, _ := msg["params"].(map[string]interface{})
		response := s.handleMethod(method, params)

		if err := encoder.Encode(response); err != nil {
			s.logger.Error("failed to encode response", map[string]any{"error": err.Error()})
			return
		}
	}
}

// handleMethod 处理方法调用
func (s *Server) handleMethod(method string, params map[string]interface{}) interface{} {
	ctx := context.Background()

	switch method {
	case "SignData":
		return s.handleSignData(ctx, params)
	case "GetAddress":
		return s.handleGetAddress(params)
	case "GetPublicKey":
		return s.handleGetPublicKey(params)
	case "SignEthTx":
		return s.handleSignEthTx(ctx, params)
	case "SignEthData":
		return s.handleSignEthData(ctx, params)
	case "SignTronTx":
		return s.handleSignTronTx(ctx, params)
	case "SignTronData":
		return s.handleSignTronData(ctx, params)
	case "SignCosmosTx":
		return s.handleSignCosmosTx(ctx, params)
	case "SignCosmosData":
		return s.handleSignCosmosData(ctx, params)
	case "SignCosethTx":
		return s.handleSignCosethTx(ctx, params)
	case "SignCosethData":
		return s.handleSignCosethData(ctx, params)
	default:
		return map[string]string{"error": fmt.Sprintf("unknown method: %s", method)}
	}
}

// handleSignData 处理通用签名请求
func (s *Server) handleSignData(ctx context.Context, params map[string]interface{}) *SignDataResponse {
	data, err := s.extractBytes(params, "data")
	if err != nil {
		return &SignDataResponse{Error: err.Error()}
	}

	sig, ok := s.signer.(signer.Signer)
	if !ok {
		return &SignDataResponse{Error: "signer does not implement Signer interface"}
	}

	signature, err := sig.SignData(ctx, data)
	if err != nil {
		return &SignDataResponse{Error: err.Error()}
	}

	return &SignDataResponse{Signature: signature}
}

// handleGetAddress 处理获取地址请求
func (s *Server) handleGetAddress(params map[string]interface{}) *GetAddressResponse {
	network, ok := params["network"].(string)
	if !ok {
		return &GetAddressResponse{Error: "invalid network parameter"}
	}

	var address string
	switch network {
	case "eth":
		ethSigner, ok := s.signer.(signer.ETHSigner)
		if !ok {
			return &GetAddressResponse{Error: "signer does not implement ETHSigner interface"}
		}
		address = ethSigner.EthAddress().Hex()
	case "tron":
		tronSigner, ok := s.signer.(signer.TronSigner)
		if !ok {
			return &GetAddressResponse{Error: "signer does not implement TronSigner interface"}
		}
		address = tronSigner.TronAddress().String()
	case "cosmos":
		cosmosSigner, ok := s.signer.(signer.CosmosSigner)
		if !ok {
			return &GetAddressResponse{Error: "signer does not implement CosmosSigner interface"}
		}
		address = cosmosSigner.CosmosAddress().String()
	case "coseth":
		cosethSigner, ok := s.signer.(signer.CosethSigner)
		if !ok {
			return &GetAddressResponse{Error: "signer does not implement CosethSigner interface"}
		}
		address = cosethSigner.CosethAddress().String()
	default:
		return &GetAddressResponse{Error: fmt.Sprintf("unsupported network: %s", network)}
	}

	return &GetAddressResponse{Address: address}
}

// handleGetPublicKey 处理获取公钥请求
func (s *Server) handleGetPublicKey(params map[string]interface{}) *GetPublicKeyResponse {
	network, ok := params["network"].(string)
	if !ok {
		return &GetPublicKeyResponse{Error: "invalid network parameter"}
	}

	var pubKey []byte
	switch network {
	case "eth":
		ethSigner, ok := s.signer.(signer.ETHSigner)
		if !ok {
			return &GetPublicKeyResponse{Error: "signer does not implement ETHSigner interface"}
		}
		pubKey = ethSigner.EthPublicKey()
	case "tron":
		tronSigner, ok := s.signer.(signer.TronSigner)
		if !ok {
			return &GetPublicKeyResponse{Error: "signer does not implement TronSigner interface"}
		}
		pubKey = tronSigner.TronPublicKey()
	case "cosmos":
		cosmosSigner, ok := s.signer.(signer.CosmosSigner)
		if !ok {
			return &GetPublicKeyResponse{Error: "signer does not implement CosmosSigner interface"}
		}
		pubKey = cosmosSigner.CosmosPubKey().Bytes()
	case "coseth":
		cosethSigner, ok := s.signer.(signer.CosethSigner)
		if !ok {
			return &GetPublicKeyResponse{Error: "signer does not implement CosethSigner interface"}
		}
		pubKey = cosethSigner.CosethPubKey().Bytes()
	default:
		return &GetPublicKeyResponse{Error: fmt.Sprintf("unsupported network: %s", network)}
	}

	return &GetPublicKeyResponse{PublicKey: pubKey}
}

// handleSignEthTx 处理签名以太坊交易请求
func (s *Server) handleSignEthTx(ctx context.Context, params map[string]interface{}) *SignEthTxResponse {
	tx_data, err := s.extractBytes(params, "tx_data")
	if err != nil {
		return &SignEthTxResponse{Error: err.Error()}
	}

	chainIDStr, ok := params["chain_id"].(string)
	if !ok {
		return &SignEthTxResponse{Error: "invalid chain_id parameter"}
	}

	chainID, ok := new(big.Int).SetString(chainIDStr, 10)
	if !ok {
		return &SignEthTxResponse{Error: "failed to parse chain_id"}
	}

	ethSigner, ok := s.signer.(signer.ETHSigner)
	if !ok {
		return &SignEthTxResponse{Error: "signer does not implement ETHSigner interface"}
	}

	// 解码交易
	var ethTx ethtypes.Transaction
	if err := rlp.DecodeBytes(tx_data, &ethTx); err != nil {
		return &SignEthTxResponse{Error: fmt.Sprintf("failed to decode transaction: %v", err)}
	}

	// 签名交易
	signedTx, err := ethSigner.SignEthTx(ctx, &ethTx, chainID)
	if err != nil {
		return &SignEthTxResponse{Error: err.Error()}
	}

	// 编码签名后的交易
	signedTxData, err := rlp.EncodeToBytes(signedTx)
	if err != nil {
		return &SignEthTxResponse{Error: fmt.Sprintf("failed to encode signed transaction: %v", err)}
	}

	return &SignEthTxResponse{SignedTxData: signedTxData}
}

// handleSignEthData 处理签名以太坊数据请求
func (s *Server) handleSignEthData(ctx context.Context, params map[string]interface{}) *SignEthDataResponse {
	data, err := s.extractBytes(params, "data")
	if err != nil {
		return &SignEthDataResponse{Error: err.Error()}
	}

	ethSigner, ok := s.signer.(signer.ETHSigner)
	if !ok {
		return &SignEthDataResponse{Error: "signer does not implement ETHSigner interface"}
	}

	signature, err := ethSigner.SignEthData(ctx, data)
	if err != nil {
		return &SignEthDataResponse{Error: err.Error()}
	}

	return &SignEthDataResponse{Signature: signature}
}

// handleSignTronTx 处理签名 Tron 交易请求
func (s *Server) handleSignTronTx(ctx context.Context, params map[string]interface{}) *SignTronTxResponse {
	tx_data, err := s.extractBytes(params, "tx_data")
	if err != nil {
		return &SignTronTxResponse{Error: err.Error()}
	}

	tronSigner, ok := s.signer.(signer.TronSigner)
	if !ok {
		return &SignTronTxResponse{Error: "signer does not implement TronSigner interface"}
	}

	// 解码交易
	var tronTx troncore.Transaction
	if err := proto.Unmarshal(tx_data, &tronTx); err != nil {
		return &SignTronTxResponse{Error: fmt.Sprintf("failed to decode transaction: %v", err)}
	}

	// 签名交易
	signedTx, err := tronSigner.SignTronTx(ctx, &tronTx)
	if err != nil {
		return &SignTronTxResponse{Error: err.Error()}
	}

	// 编码签名后的交易
	signedTxData, err := proto.Marshal(signedTx)
	if err != nil {
		return &SignTronTxResponse{Error: fmt.Sprintf("failed to encode signed transaction: %v", err)}
	}

	return &SignTronTxResponse{SignedTxData: signedTxData}
}

// handleSignTronData 处理签名 Tron 数据请求
func (s *Server) handleSignTronData(ctx context.Context, params map[string]interface{}) *SignTronDataResponse {
	data, err := s.extractBytes(params, "data")
	if err != nil {
		return &SignTronDataResponse{Error: err.Error()}
	}

	tronSigner, ok := s.signer.(signer.TronSigner)
	if !ok {
		return &SignTronDataResponse{Error: "signer does not implement TronSigner interface"}
	}

	signature, err := tronSigner.SignTronData(ctx, data)
	if err != nil {
		return &SignTronDataResponse{Error: err.Error()}
	}

	return &SignTronDataResponse{Signature: signature}
}

// handleSignCosmosTx 处理签名 Cosmos 交易请求
func (s *Server) handleSignCosmosTx(ctx context.Context, params map[string]interface{}) *SignCosmosTxResponse {
	signDocBytes, err := s.extractBytes(params, "sign_doc")
	if err != nil {
		return &SignCosmosTxResponse{Error: err.Error()}
	}

	cosmosSigner, ok := s.signer.(signer.CosmosSigner)
	if !ok {
		return &SignCosmosTxResponse{Error: "signer does not implement CosmosSigner interface"}
	}

	// 解码 SignDoc (gogo protobuf 格式)
	var signDoc cosmostx.SignDoc
	if err := gogoproto.Unmarshal(signDocBytes, &signDoc); err != nil {
		return &SignCosmosTxResponse{Error: fmt.Sprintf("failed to decode sign doc: %v", err)}
	}

	// 签名
	signature, err := cosmosSigner.SignCosmosTx(ctx, &signDoc)
	if err != nil {
		return &SignCosmosTxResponse{Error: err.Error()}
	}

	return &SignCosmosTxResponse{Signature: signature}
}

// handleSignCosmosData 处理签名 Cosmos 数据请求
func (s *Server) handleSignCosmosData(ctx context.Context, params map[string]interface{}) *SignCosmosDataResponse {
	data, err := s.extractBytes(params, "data")
	if err != nil {
		return &SignCosmosDataResponse{Error: err.Error()}
	}

	cosmosSigner, ok := s.signer.(signer.CosmosSigner)
	if !ok {
		return &SignCosmosDataResponse{Error: "signer does not implement CosmosSigner interface"}
	}

	signature, err := cosmosSigner.SignCosmosData(ctx, data)
	if err != nil {
		return &SignCosmosDataResponse{Error: err.Error()}
	}

	return &SignCosmosDataResponse{Signature: signature}
}

// handleSignCosethTx 处理签名 Coseth 交易请求
func (s *Server) handleSignCosethTx(ctx context.Context, params map[string]interface{}) *SignCosethTxResponse {
	signDocBytes, err := s.extractBytes(params, "sign_doc")
	if err != nil {
		return &SignCosethTxResponse{Error: err.Error()}
	}

	cosethSigner, ok := s.signer.(signer.CosethSigner)
	if !ok {
		return &SignCosethTxResponse{Error: "signer does not implement CosethSigner interface"}
	}

	// 解码 SignDoc (gogo protobuf 格式)
	var signDoc cosmostx.SignDoc
	if err := gogoproto.Unmarshal(signDocBytes, &signDoc); err != nil {
		return &SignCosethTxResponse{Error: fmt.Sprintf("failed to decode sign doc: %v", err)}
	}

	// 签名
	signature, err := cosethSigner.SignCosethTx(ctx, &signDoc)
	if err != nil {
		return &SignCosethTxResponse{Error: err.Error()}
	}

	return &SignCosethTxResponse{Signature: signature}
}

// handleSignCosethData 处理签名 Coseth 数据请求
func (s *Server) handleSignCosethData(ctx context.Context, params map[string]interface{}) *SignCosethDataResponse {
	data, err := s.extractBytes(params, "data")
	if err != nil {
		return &SignCosethDataResponse{Error: err.Error()}
	}

	cosethSigner, ok := s.signer.(signer.CosethSigner)
	if !ok {
		return &SignCosethDataResponse{Error: "signer does not implement CosethSigner interface"}
	}

	signature, err := cosethSigner.SignCosethData(ctx, data)
	if err != nil {
		return &SignCosethDataResponse{Error: err.Error()}
	}

	return &SignCosethDataResponse{Signature: signature}
}

// extractBytes 从参数中提取字节数组
func (s *Server) extractBytes(params map[string]interface{}, key string) ([]byte, error) {
	val, ok := params[key]
	if !ok {
		return nil, fmt.Errorf("missing parameter: %s", key)
	}

	// 尝试从不同类型转换
	switch v := val.(type) {
	case []byte:
		return v, nil
	case string:
		// Base64 解码
		return base64.StdEncoding.DecodeString(v)
	case []interface{}:
		// JSON 数组形式的字节
		result := make([]byte, len(v))
		for i, item := range v {
			if num, ok := item.(float64); ok {
				result[i] = byte(num)
			} else {
				return nil, fmt.Errorf("invalid byte value at index %d", i)
			}
		}
		return result, nil
	default:
		return nil, fmt.Errorf("invalid type for parameter %s", key)
	}
}

// sendError 发送错误响应
func (s *Server) sendError(encoder *json.Encoder, message string) {
	_ = encoder.Encode(map[string]string{"error": message})
}
