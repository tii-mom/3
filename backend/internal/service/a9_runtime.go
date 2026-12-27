package service

import (
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/a9"
)

const (
	// Merchant wallet is the 3API receiving wallet supplied for this integration.
	DefaultA9MerchantWalletRaw = "0:7ff3530540031ce49a4f6d57aa8a56425de79ef5e54f793a29454d11fee9e4f6"
	// Canonical A9 Jetton master on TON mainnet (verified on-chain).
	DefaultA9JettonMasterRaw = "0:f9111a278b78af87534434838507b2eabe4099c42ba41c49ccc43250bc669b80"
	DefaultA9TonCenterV3URL  = "https://toncenter.com/api/v3"
	DefaultA9TonCenterV2URL  = "https://toncenter.com/api/v2"
	DefaultA9DappOrigin      = "https://3api.shop"
	a9PaymentTTL             = 30 * time.Minute
	a9JettonDecimals         = 9
)

// A9RuntimeConfig is deployment configuration. The mutable pricing anchor lives
// in a9_payment_settings; wallet/master/network are deliberately environment-only.
type A9RuntimeConfig struct {
	Network                string
	ChainID                string
	JettonMasterRaw        string
	JettonMasterFriendly   string
	MerchantWalletRaw      string
	MerchantWalletFriendly string
	DappOrigin             string
	DappDomain             string
	TonCenterV3URL         string
	TonCenterV2URL         string
	TonCenterAPIKey        string
	PaymentEnabled         bool
	UnifiedCheckoutEnabled bool
	unifiedCheckoutAll     bool
	unifiedCheckoutUserIDs map[int64]struct{}
	ConfigError            string
}

func envString(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	value := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	if value == "" {
		return fallback
	}
	return value != "0" && value != "false" && value != "no" && value != "off"
}

func loadA9RuntimeConfig() A9RuntimeConfig {
	cfg := A9RuntimeConfig{
		Network:         strings.ToLower(envString("A9_NETWORK", "mainnet")),
		TonCenterV3URL:  strings.TrimRight(envString("A9_TONCENTER_API_URL", DefaultA9TonCenterV3URL), "/"),
		TonCenterV2URL:  strings.TrimRight(envString("A9_TONCENTER_V2_API_URL", DefaultA9TonCenterV2URL), "/"),
		TonCenterAPIKey: envString("A9_TONCENTER_API_KEY", os.Getenv("TONCENTER_API_KEY")),
		PaymentEnabled:  envBool("A9_PAYMENT_ENABLED", true),
		// Explicit opt-in. Never infer this from the existing shop switch.
		UnifiedCheckoutEnabled: os.Getenv("A9_UNIFIED_CHECKOUT_ENABLED") == "true",
		DappOrigin:             strings.TrimRight(envString("A9_DAPP_ORIGIN", DefaultA9DappOrigin), "/"),
	}
	// Never treat an invalid list as an empty one, or an invalid mode as list mode.
	ids := os.Getenv("A9_UNIFIED_CHECKOUT_ALLOWED_USER_IDS")
	switch os.Getenv("A9_UNIFIED_CHECKOUT_ALL_USERS") {
	case "", "false":
		cfg.unifiedCheckoutUserIDs = parseA9UnifiedCheckoutUserIDs(ids)
	case "true":
		cfg.unifiedCheckoutAll = ids == ""
	}

	switch cfg.Network {
	case "mainnet":
		cfg.ChainID = a9.Mainnet
	default:
		// The TON Connect client and production A9 Jetton master are mainnet-only.
		cfg.ConfigError = "unsupported A9_NETWORK (mainnet only)"
	}

	merchantInput := envString("A9_MERCHANT_WALLET", DefaultA9MerchantWalletRaw)
	merchant, err := a9.ParseAddress(merchantInput)
	if err != nil || merchant.Workchain != 0 {
		cfg.ConfigError = "invalid A9_MERCHANT_WALLET"
	} else {
		cfg.MerchantWalletRaw = merchant.Raw()
		cfg.MerchantWalletFriendly = merchant.String()
	}

	masterInput := strings.TrimSpace(os.Getenv("A9_JETTON_MASTER_ADDRESS"))
	if masterInput == "" && cfg.Network == "mainnet" {
		masterInput = DefaultA9JettonMasterRaw
	}
	master, err := a9.ParseAddress(masterInput)
	if err != nil || master.Workchain != 0 {
		if cfg.ConfigError == "" {
			cfg.ConfigError = "invalid A9_JETTON_MASTER_ADDRESS"
		}
	} else {
		cfg.JettonMasterRaw = master.Raw()
		cfg.JettonMasterFriendly = master.String()
	}

	u, err := url.Parse(cfg.DappOrigin)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		if cfg.ConfigError == "" {
			cfg.ConfigError = "invalid A9_DAPP_ORIGIN"
		}
	} else {
		cfg.DappDomain = strings.ToLower(u.Host)
	}
	if cfg.TonCenterV3URL == "" {
		cfg.TonCenterV3URL = DefaultA9TonCenterV3URL
	}
	return cfg
}

func (c A9RuntimeConfig) PaymentReady() bool {
	return c.ConfigError == "" && c.PaymentEnabled && c.MerchantWalletRaw != "" && c.JettonMasterRaw != "" && c.ChainID != ""
}

func (c A9RuntimeConfig) WalletLoginReady() bool {
	return c.ConfigError == "" && c.ChainID != "" && c.DappDomain != ""
}

func (c A9RuntimeConfig) PaymentTTL() time.Duration {
	if raw := strings.TrimSpace(os.Getenv("A9_PAYMENT_TTL_MINUTES")); raw != "" {
		if minutes, err := strconv.Atoi(raw); err == nil && minutes >= 5 && minutes <= 1440 {
			return time.Duration(minutes) * time.Minute
		}
	}
	return a9PaymentTTL
}

func (c A9RuntimeConfig) ManifestURLPath() string {
	return "/a9/tonconnect-manifest"
}

func (c A9RuntimeConfig) ManifestIconURL() string {
	return c.DappOrigin + "/icon-192.png"
}
