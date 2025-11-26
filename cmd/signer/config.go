package main

import (
	"errors"
	"fmt"

	"github.com/st-chain/me-bridge/config"
)

type SignerConfig struct {
	APIType        string                `yaml:"api_type"`         // 接口类型（tcp 或 unix）
	APIPath        string                `yaml:"api_path"`         // gRPC 服务器路径
	MsgVerifierKey string                `yaml:"msg_verifier_key"` // 消息验证公钥（十六进制编码）
	TxRestrictions []TxRestrictionConfig `yaml:"tx_restrictions"`  // 交易限制配置
	LogConfig      config.LogConfig      `yaml:"log_config"`       // 日志配置
}

type TxRestrictionConfig struct {
	Network         string   `yaml:"network"`          // 网络类型（bsc, tron, meta）
	ContractAddress string   `yaml:"contract_address"` // 合约地址
	TxTypes         []string `yaml:"tx_types"`         // 允许的交易类型（方法签名列表）
}

// Verify 验证签名器配置
func (c *SignerConfig) Verify() error {
	if c.APIType != "tcp" && c.APIType != "unix" {
		return errors.New("network must be 'tcp' or 'unix'")
	}
	if c.APIPath == "" {
		return errors.New("address cannot be empty")
	}
	if c.MsgVerifierKey == "" {
		return errors.New("verifier_key cannot be empty")
	}
	if err := c.LogConfig.Verify(); err != nil {
		return fmt.Errorf("log config error: %w", err)
	}
	return nil
}
