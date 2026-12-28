package operation_setting

import (
	"fmt"
	"math"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/config"
)

type QuotaSetting struct {
	EnableFreeModelPreConsume bool    `json:"enable_free_model_pre_consume"` // 是否对免费模型启用预消耗
	TrustQuotaUSD             float64 `json:"trust_quota_usd"`               // 钱包免预扣门槛，0 表示禁用
	PreConsumeMultiplier      float64 `json:"pre_consume_multiplier"`        // 预计输入费用的预扣倍率，仅影响预留

	// ReserveOutputCost also reserves the longest possible answer of a text
	// request, so that parallel requests cannot spend more than the balance.
	// While it is on, TrustQuotaUSD does not apply to those requests.
	ReserveOutputCost bool `json:"reserve_output_cost"`
	// DefaultOutputTokens is the answer length reserved for a request that sets
	// no limit itself; ModelOutputTokens overrides it per model.
	DefaultOutputTokens int            `json:"default_output_tokens"`
	ModelOutputTokens   map[string]int `json:"model_output_tokens"`
	// ModelThinkingTokens lists models that do not count their thinking inside
	// the client's answer limit, with the tokens to reserve on top of the limit.
	ModelThinkingTokens map[string]int `json:"model_thinking_tokens"`
}

// 默认配置
var quotaSetting = QuotaSetting{
	EnableFreeModelPreConsume: true,
	TrustQuotaUSD:             10,
	PreConsumeMultiplier:      1,
	DefaultOutputTokens:       128000,
	ModelOutputTokens:         map[string]int{},
	ModelThinkingTokens:       map[string]int{},
}

// maxOutputTokensSetting matches the bound on client max_tokens fields.
const maxOutputTokensSetting = math.MaxInt32 / 2

func init() {
	// 注册到全局配置管理器
	config.GlobalConfig.Register("quota_setting", &quotaSetting)
}

func GetQuotaSetting() *QuotaSetting {
	return &quotaSetting
}

// ValidateQuotaOption validates reservation settings before they are persisted.
func ValidateQuotaOption(key, value string) error {
	switch key {
	case "quota_setting.reserve_output_cost":
		if _, err := strconv.ParseBool(value); err != nil {
			return fmt.Errorf("%s must be true or false", key)
		}
		return nil
	case "quota_setting.default_output_tokens":
		tokens, err := strconv.Atoi(value)
		if err != nil || tokens < 1 || tokens > maxOutputTokensSetting {
			return fmt.Errorf("%s must be a whole number from 1 to %d", key, maxOutputTokensSetting)
		}
		return nil
	case "quota_setting.model_output_tokens", "quota_setting.model_thinking_tokens":
		var limits map[string]int
		if err := common.UnmarshalJsonStr(value, &limits); err != nil {
			return fmt.Errorf("%s must be a JSON object of model names and whole numbers: %w", key, err)
		}
		for model, tokens := range limits {
			if tokens < 1 || tokens > maxOutputTokensSetting {
				return fmt.Errorf("%s: %s must be from 1 to %d", key, model, maxOutputTokensSetting)
			}
		}
		return nil
	}
	if key != "quota_setting.trust_quota_usd" && key != "quota_setting.pre_consume_multiplier" {
		return nil
	}
	number, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(number) || math.IsInf(number, 0) || number < 0 {
		return fmt.Errorf("%s must be a finite non-negative number", key)
	}
	if key == "quota_setting.pre_consume_multiplier" && number == 0 {
		return fmt.Errorf("%s must be greater than zero", key)
	}
	return nil
}

// OutputTokensFor returns the answer length to reserve for a request that sets
// no limit. The first model name with an entry wins.
func (s *QuotaSetting) OutputTokensFor(modelNames ...string) int {
	for _, name := range modelNames {
		if tokens := s.ModelOutputTokens[name]; tokens > 0 {
			return tokens
		}
	}
	return s.DefaultOutputTokens
}

// ThinkingTokensFor returns the tokens to reserve on top of a client's answer
// limit. The first model name with an entry wins.
func (s *QuotaSetting) ThinkingTokensFor(modelNames ...string) int {
	for _, name := range modelNames {
		if tokens := s.ModelThinkingTokens[name]; tokens > 0 {
			return tokens
		}
	}
	return 0
}

// InputPreConsumeMultiplier rejects invalid runtime settings as well as invalid saves.
func InputPreConsumeMultiplier() (float64, error) {
	multiplier := quotaSetting.PreConsumeMultiplier
	if multiplier <= 0 || math.IsNaN(multiplier) || math.IsInf(multiplier, 0) {
		return 0, fmt.Errorf("pre-consume multiplier must be a finite number greater than zero")
	}
	return multiplier, nil
}
