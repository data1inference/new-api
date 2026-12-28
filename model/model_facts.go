package model

import (
	"database/sql/driver"
	"fmt"
	"slices"
	"time"

	"github.com/QuantumNous/new-api/common"
)

const maxModelFactCount = 1_000_000_000_000_000 // 10^15, exact in JavaScript

var modelModalities = []string{"text", "image", "audio", "video", "file"}

// ModelFacts describes a model to customers on its catalog page. It never
// affects routing or billing. An unknown fact stays empty and is not shown.
type ModelFacts struct {
	ContextLength    int64    `json:"context_length,omitempty"`
	MaxOutputTokens  int64    `json:"max_output_tokens,omitempty"`
	ParameterCount   int64    `json:"parameter_count,omitempty"`
	KnowledgeCutoff  string   `json:"knowledge_cutoff,omitempty"` // YYYY-MM or YYYY-MM-DD
	ReleaseDate      string   `json:"release_date,omitempty"`     // YYYY-MM or YYYY-MM-DD
	InputModalities  []string `json:"input_modalities,omitempty"`
	OutputModalities []string `json:"output_modalities,omitempty"`
}

func (f ModelFacts) Value() (driver.Value, error) {
	data, err := common.Marshal(&f)
	if err != nil {
		return nil, err
	}
	return string(data), nil
}

func (f *ModelFacts) Scan(value any) error {
	data := jsonScanBytes(value)
	if len(data) == 0 {
		*f = ModelFacts{}
		return nil
	}
	return common.Unmarshal(data, f)
}

// Validate accepts nil, which leaves the stored facts unchanged.
func (f *ModelFacts) Validate() error {
	if f == nil {
		return nil
	}
	for name, count := range map[string]int64{
		"context_length": f.ContextLength, "max_output_tokens": f.MaxOutputTokens, "parameter_count": f.ParameterCount,
	} {
		if count < 0 || count > maxModelFactCount {
			return fmt.Errorf("%s must be from 0 to %d", name, int64(maxModelFactCount))
		}
	}
	for name, date := range map[string]string{"knowledge_cutoff": f.KnowledgeCutoff, "release_date": f.ReleaseDate} {
		if date == "" {
			continue
		}
		_, monthErr := time.Parse("2006-01", date)
		_, dayErr := time.Parse(time.DateOnly, date)
		if monthErr != nil && dayErr != nil {
			return fmt.Errorf("%s must be a date like 2026-10 or 2026-10-26", name)
		}
	}
	for name, modalities := range map[string][]string{"input_modalities": f.InputModalities, "output_modalities": f.OutputModalities} {
		for i, modality := range modalities {
			if !slices.Contains(modelModalities, modality) || slices.Contains(modalities[:i], modality) {
				return fmt.Errorf("%s must list each of %v at most once", name, modelModalities)
			}
		}
	}
	return nil
}
