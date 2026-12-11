package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestNormalizeCodexModelsClientVersion 覆盖清单版本门槛的纯函数规则。
//
// 上游按描述符 minimal_client_version 过滤模型（GPT-6.3 Astra = 0.177.x），
// 网关已用 codexCLIVersion 向上游声明请求身份，清单必须取同一版本，
// 否则会出现「能调用但选择器看不到」的不一致。
func TestNormalizeCodexModelsClientVersion(t *testing.T) {
	t.Parallel()

	// 空版本：按网关声明版本申请，不能回落到更旧的探测版本。
	require.Equal(t, codexCLIVersion, normalizeCodexModelsClientVersion(""))

	// 低于声明版本：抬到 codexCLIVersion（桌面端 0.177.0-alpha.x 即属此类）。
	for _, version := range []string{
		"0.144.1",
		"0.175.0",
		"0.177.0",
		"0.177.0-alpha.2.1",
		"v0.170.0",
		"  0.166.0  ",
	} {
		require.Equal(t, codexCLIVersion, normalizeCodexModelsClientVersion(version), version)
	}

	// 高于或等于声明版本：保留客户端原值，不篡改更新的客户端。
	for _, version := range []string{"0.178.0", "0.180.0", "0.190.3"} {
		require.Equal(t, version, normalizeCodexModelsClientVersion(version), version)
	}
}
