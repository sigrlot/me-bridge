package grpc

import (
	"context"
	"math/big"
	"net"

	cosmostx "github.com/cosmos/cosmos-sdk/types/tx"
	ethtypes "github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/rlp"
	"github.com/fbsobreira/gotron-sdk/pkg/proto/core"
	gogoproto "github.com/gogo/protobuf/proto"
	"github.com/st-chain/me-bridge/log"
	sign "github.com/st-chain/me-bridge/signer"
	"github.com/st-chain/me-bridge/signer/grpc/api"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

// Server gRPC 签名服务器
type Server struct {
	signer        sign.Signer   // 签名器实例，支持 ETHSigner, TronSigner, CosmosSigner, CosethSigner
	msgVerifier   sign.Verifier // 用于消息验证的验证器
	txRestriction TxRestriction // 交易类型限制
	server        *grpc.Server
	listener      net.Listener
	logger        log.Logger
}

// NewServer 创建新的 gRPC 服务器
func NewServer(network, addr string, signer sign.Signer, msgVerifier sign.Verifier, txRestrict TxRestriction) (*Server, error) {
	listener, err := net.Listen(network, addr)
	if err != nil {
		return nil, err
	}

	server := grpc.NewServer()
	s := &Server{
		signer:        signer,
		msgVerifier:   msgVerifier,
		txRestriction: txRestrict,
		server:        server,
		listener:      listener,
		logger:        *log.WithComponent("gRPCServer"),
	}

	// 注册服务
	api.RegisterETHSignerServer(server, &ethSignerServer{signer: signer, verifier: msgVerifier, txRestriction: txRestrict.ETHTxRestrictionFunc})
	api.RegisterTronSignerServer(server, &tronSignerServer{signer: signer, verifier: msgVerifier, txRestriction: txRestrict.TronTxRestrictionFunc})
	api.RegisterCosmosSignerServer(server, &cosmosSignerServer{signer: signer, verifier: msgVerifier, txRestriction: txRestrict.CosmosTxRestrictionFunc})
	api.RegisterCosethSignerServer(server, &cosethSignerServer{signer: signer, verifier: msgVerifier, txRestriction: txRestrict.CosethTxRestrictionFunc})

	return s, nil
}

// Start 启动 gRPC 服务器
func (s *Server) Start() error {
	s.logger.Info("gRPC server starting", map[string]any{"address": s.listener.Addr().String()})
	return s.server.Serve(s.listener)
}

// Stop 停止 gRPC 服务器
func (s *Server) Stop() {
	s.server.GracefulStop()
}

// ethSignerServer ETH签名器服务实现
type ethSignerServer struct {
	signer        interface{}
	verifier      sign.Verifier
	txRestriction ETHTxRestrictionFunc
}

func (s *ethSignerServer) EthAddress(ctx context.Context, req *api.EthAddressRequest) (*api.EthAddressReply, error) {
	ethSigner, ok := s.signer.(sign.ETHSigner)
	if !ok {
		return nil, status.Errorf(codes.Unavailable, "signer does not implement ETHSigner interface")
	}

	address := ethSigner.EthAddress()
	return &api.EthAddressReply{Address: address.Bytes()}, nil
}

func (s *ethSignerServer) EthPublicKey(ctx context.Context, req *api.EthPublicKeyRequest) (*api.EthPublicKeyReply, error) {
	ethSigner, ok := s.signer.(sign.ETHSigner)
	if !ok {
		return nil, status.Errorf(codes.Unavailable, "signer does not implement ETHSigner interface")
	}

	publicKey := ethSigner.EthPublicKey()
	return &api.EthPublicKeyReply{PublicKey: publicKey}, nil
}

func (s *ethSignerServer) SignEthTx(ctx context.Context, req *api.SignEthTxRequest) (*api.SignEthTxReply, error) {
	// 验证请求签名
	requestData := append(req.RawTx, []byte(req.ChainId)...)
	valid, verifyErr := s.verifier.VerifyData(ctx, requestData, req.Signature)
	if verifyErr != nil {
		return nil, status.Errorf(codes.Unauthenticated, "failed to verify request signature: %v", verifyErr)
	}
	if !valid {
		return nil, status.Errorf(codes.Unauthenticated, "invalid request signature")
	}

	ethSigner, ok := s.signer.(sign.ETHSigner)
	if !ok {
		return nil, status.Errorf(codes.Unavailable, "signer does not implement ETHSigner interface")
	}

	chainID, ok := new(big.Int).SetString(req.ChainId, 10)
	if !ok {
		return nil, status.Errorf(codes.InvalidArgument, "invalid chain_id")
	}

	// 解码交易
	var ethTx ethtypes.Transaction
	if err := rlp.DecodeBytes(req.RawTx, &ethTx); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "failed to decode transaction: %v", err)
	}

	// 检查交易类型限制
	if s.txRestriction != nil && !s.txRestriction(&ethTx) {
		return nil, status.Errorf(codes.PermissionDenied, "transaction is not allowed by restriction function")
	}

	// 签名交易
	signedTx, err := ethSigner.SignEthTx(ctx, &ethTx, chainID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to sign transaction: %v", err)
	}

	// 编码签名后的交易
	signedTxData, err := rlp.EncodeToBytes(signedTx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to encode signed transaction: %v", err)
	}

	return &api.SignEthTxReply{SignedTx: signedTxData}, nil
}

func (s *ethSignerServer) SignEthData(ctx context.Context, req *api.SignEthDataRequest) (*api.SignEthDataReply, error) {
	// 验证请求签名
	valid, err := s.verifier.VerifyData(ctx, req.Data, req.Signature)
	if err != nil {
		return nil, status.Errorf(codes.Unauthenticated, "failed to verify request signature: %v", err)
	}
	if !valid {
		return nil, status.Errorf(codes.Unauthenticated, "invalid request signature")
	}

	ethSigner, ok := s.signer.(sign.ETHSigner)
	if !ok {
		return nil, status.Errorf(codes.Unavailable, "signer does not implement ETHSigner interface")
	}

	signature, err := ethSigner.SignEthData(ctx, req.Data)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to sign data: %v", err)
	}

	return &api.SignEthDataReply{Signature: signature}, nil
}

// tronSignerServer Tron签名器服务实现
type tronSignerServer struct {
	signer        interface{}
	verifier      sign.Verifier
	txRestriction TronTxRestrictionFunc
}

func (s *tronSignerServer) TronAddress(ctx context.Context, req *api.TronAddressRequest) (*api.TronAddressReply, error) {
	tronSigner, ok := s.signer.(sign.TronSigner)
	if !ok {
		return nil, status.Errorf(codes.Unavailable, "signer does not implement TronSigner interface")
	}

	address := tronSigner.TronAddress()
	return &api.TronAddressReply{Address: address.Bytes()}, nil
}

func (s *tronSignerServer) TronPublicKey(ctx context.Context, req *api.TronPublicKeyRequest) (*api.TronPublicKeyReply, error) {
	tronSigner, ok := s.signer.(sign.TronSigner)
	if !ok {
		return nil, status.Errorf(codes.Unavailable, "signer does not implement TronSigner interface")
	}

	publicKey := tronSigner.TronPublicKey()
	return &api.TronPublicKeyReply{PublicKey: publicKey}, nil
}

func (s *tronSignerServer) SignTronTx(ctx context.Context, req *api.SignTronTxRequest) (*api.SignTronTxReply, error) {
	// 验证请求签名
	valid, verifyErr := s.verifier.VerifyData(ctx, req.RawTx, req.Signature)
	if verifyErr != nil {
		return nil, status.Errorf(codes.Unauthenticated, "failed to verify request signature: %v", verifyErr)
	}
	if !valid {
		return nil, status.Errorf(codes.Unauthenticated, "invalid request signature")
	}

	tronSigner, ok := s.signer.(sign.TronSigner)
	if !ok {
		return nil, status.Errorf(codes.Unavailable, "signer does not implement TronSigner interface")
	}

	// 解码交易
	var tronTx core.Transaction
	if err := proto.Unmarshal(req.RawTx, &tronTx); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "failed to decode transaction: %v", err)
	}

	// 检查交易类型限制
	if s.txRestriction != nil && !s.txRestriction(&tronTx) {
		return nil, status.Errorf(codes.PermissionDenied, "transaction is not allowed by restriction function")
	}

	// 签名交易
	signedTx, err := tronSigner.SignTronTx(ctx, &tronTx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to sign transaction: %v", err)
	}

	// 编码签名后的交易
	signedTxData, err := proto.Marshal(signedTx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to encode signed transaction: %v", err)
	}

	return &api.SignTronTxReply{SignedTx: signedTxData}, nil
}

func (s *tronSignerServer) SignTronData(ctx context.Context, req *api.SignTronDataRequest) (*api.SignTronDataReply, error) {
	// 验证请求签名
	valid, verifyErr := s.verifier.VerifyData(ctx, req.Data, req.Signature)
	if verifyErr != nil {
		return nil, status.Errorf(codes.Unauthenticated, "failed to verify request signature: %v", verifyErr)
	}
	if !valid {
		return nil, status.Errorf(codes.Unauthenticated, "invalid request signature")
	}

	tronSigner, ok := s.signer.(sign.TronSigner)
	if !ok {
		return nil, status.Errorf(codes.Unavailable, "signer does not implement TronSigner interface")
	}

	signature, err := tronSigner.SignTronData(ctx, req.Data)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to sign data: %v", err)
	}

	return &api.SignTronDataReply{Signature: signature}, nil
}

// cosmosSignerServer Cosmos签名器服务实现
type cosmosSignerServer struct {
	signer        interface{}
	verifier      sign.Verifier
	txRestriction CosmosTxRestrictionFunc
}

func (s *cosmosSignerServer) CosmosAddress(ctx context.Context, req *api.CosmosAddressRequest) (*api.CosmosAddressReply, error) {
	cosmosSigner, ok := s.signer.(sign.CosmosSigner)
	if !ok {
		return nil, status.Errorf(codes.Unavailable, "signer does not implement CosmosSigner interface")
	}

	address := cosmosSigner.CosmosAddress()
	return &api.CosmosAddressReply{Address: address.Bytes()}, nil
}

func (s *cosmosSignerServer) CosmosPublicKey(ctx context.Context, req *api.CosmosPublicKeyRequest) (*api.CosmosPublicKeyReply, error) {
	cosmosSigner, ok := s.signer.(sign.CosmosSigner)
	if !ok {
		return nil, status.Errorf(codes.Unavailable, "signer does not implement CosmosSigner interface")
	}

	publicKey := cosmosSigner.CosmosPubKey()
	return &api.CosmosPublicKeyReply{PublicKey: publicKey.Bytes()}, nil
}

func (s *cosmosSignerServer) SignCosmosTx(ctx context.Context, req *api.SignCosmosTxRequest) (*api.SignCosmosTxReply, error) {
	// 验证请求签名
	valid, verifyErr := s.verifier.VerifyData(ctx, req.SignDoc, req.Signature)
	if verifyErr != nil {
		return nil, status.Errorf(codes.Unauthenticated, "failed to verify request signature: %v", verifyErr)
	}
	if !valid {
		return nil, status.Errorf(codes.Unauthenticated, "invalid request signature")
	}

	cosmosSigner, ok := s.signer.(sign.CosmosSigner)
	if !ok {
		return nil, status.Errorf(codes.Unavailable, "signer does not implement CosmosSigner interface")
	}

	// 解码 SignDoc (使用gogo/protobuf)
	var signDoc cosmostx.SignDoc
	if err := gogoproto.Unmarshal(req.SignDoc, &signDoc); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "failed to decode sign doc: %v", err)
	}

	// 检查交易类型限制
	if s.txRestriction != nil && !s.txRestriction(&signDoc) {
		return nil, status.Errorf(codes.PermissionDenied, "transaction is not allowed by restriction function")
	}

	// 签名
	signature, err := cosmosSigner.SignCosmosTx(ctx, &signDoc)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to sign transaction: %v", err)
	}

	return &api.SignCosmosTxReply{Signature: signature}, nil
}

func (s *cosmosSignerServer) SignCosmosData(ctx context.Context, req *api.SignCosmosDataRequest) (*api.SignCosmosDataReply, error) {
	// 验证请求签名
	valid, verifyErr := s.verifier.VerifyData(ctx, req.Data, req.Signature)
	if verifyErr != nil {
		return nil, status.Errorf(codes.Unauthenticated, "failed to verify request signature: %v", verifyErr)
	}
	if !valid {
		return nil, status.Errorf(codes.Unauthenticated, "invalid request signature")
	}

	cosmosSigner, ok := s.signer.(sign.CosmosSigner)
	if !ok {
		return nil, status.Errorf(codes.Unavailable, "signer does not implement CosmosSigner interface")
	}

	signature, err := cosmosSigner.SignCosmosData(ctx, req.Data)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to sign data: %v", err)
	}

	return &api.SignCosmosDataReply{Signature: signature}, nil
}

// cosethSignerServer Coseth签名器服务实现
type cosethSignerServer struct {
	signer        interface{}
	verifier      sign.Verifier
	txRestriction CosethTxRestrictionFunc
}

func (s *cosethSignerServer) CosethAddress(ctx context.Context, req *api.CosethAddressRequest) (*api.CosethAddressReply, error) {
	cosethSigner, ok := s.signer.(sign.CosethSigner)
	if !ok {
		return nil, status.Errorf(codes.Unavailable, "signer does not implement CosethSigner interface")
	}

	address := cosethSigner.CosethAddress()
	return &api.CosethAddressReply{Address: address.Bytes()}, nil
}

func (s *cosethSignerServer) CosethPublicKey(ctx context.Context, req *api.CosethPublicKeyRequest) (*api.CosethPublicKeyReply, error) {
	cosethSigner, ok := s.signer.(sign.CosethSigner)
	if !ok {
		return nil, status.Errorf(codes.Unavailable, "signer does not implement CosethSigner interface")
	}

	publicKey := cosethSigner.CosethPubKey()
	return &api.CosethPublicKeyReply{PublicKey: publicKey.Bytes()}, nil
}

func (s *cosethSignerServer) SignCosethTx(ctx context.Context, req *api.SignCosethTxRequest) (*api.SignCosethTxReply, error) {
	// 验证请求签名
	valid, verifyErr := s.verifier.VerifyData(ctx, req.SignDoc, req.Signature)
	if verifyErr != nil {
		return nil, status.Errorf(codes.Unauthenticated, "failed to verify request signature: %v", verifyErr)
	}
	if !valid {
		return nil, status.Errorf(codes.Unauthenticated, "invalid request signature")
	}

	cosethSigner, ok := s.signer.(sign.CosethSigner)
	if !ok {
		return nil, status.Errorf(codes.Unavailable, "signer does not implement CosethSigner interface")
	}

	// 解码 SignDoc (使用gogo/protobuf)
	var signDoc cosmostx.SignDoc
	if err := gogoproto.Unmarshal(req.SignDoc, &signDoc); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "failed to decode sign doc: %v", err)
	}

	// 检查交易类型限制
	if s.txRestriction != nil && !s.txRestriction(&signDoc) {
		return nil, status.Errorf(codes.PermissionDenied, "transaction is not allowed by restriction function")
	}

	// 签名
	signature, err := cosethSigner.SignCosethTx(ctx, &signDoc)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to sign transaction: %v", err)
	}

	return &api.SignCosethTxReply{Signature: signature}, nil
}

func (s *cosethSignerServer) SignCosethData(ctx context.Context, req *api.SignCosethDataRequest) (*api.SignCosethDataReply, error) {
	// 验证请求签名
	valid, verifyErr := s.verifier.VerifyData(ctx, req.Data, req.Signature)
	if verifyErr != nil {
		return nil, status.Errorf(codes.Unauthenticated, "failed to verify request signature: %v", verifyErr)
	}
	if !valid {
		return nil, status.Errorf(codes.Unauthenticated, "invalid request signature")
	}

	cosethSigner, ok := s.signer.(sign.CosethSigner)
	if !ok {
		return nil, status.Errorf(codes.Unavailable, "signer does not implement CosethSigner interface")
	}

	signature, err := cosethSigner.SignCosethData(ctx, req.Data)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to sign data: %v", err)
	}

	return &api.SignCosethDataReply{Signature: signature}, nil
}
