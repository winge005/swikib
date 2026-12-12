package persistencelocal

import (
	"encoding/json"
	"os"
	"sync"
	"time"
)

const AnalysisStateFile = "analysis-state.json"

// AnalysisState is the checkpoint that is written to disk so an analysis can
// be paused and resumed later, even after a server restart.
type AnalysisState struct {
	Category       string            `json:"category"`
	CategoryIndex  int               `json:"category_index"`
	PageIndex      int               `json:"page_index"`
	LastPageID     int               `json:"last_page_id"`
	CompletedPages int               `json:"completed_pages"`
	TotalPages     int               `json:"total_pages"`
	Percent        int               `json:"percent"`
	Pairs          []SimilarPagePair `json:"pairs"`
	Paused         bool              `json:"paused"`
	Completed      bool              `json:"completed"`
	UpdatedAt      string            `json:"updated_at"`
}

type AnalysisStateInfo struct {
	Exists     bool   `json:"exists"`
	Paused     bool   `json:"paused"`
	Completed  bool   `json:"completed"`
	Category   string `json:"category"`
	PageIndex  int    `json:"page_index"`
	TotalPages int    `json:"total_pages"`
	Percent    int    `json:"percent"`
	Pairs      int    `json:"pairs"`
	UpdatedAt  string `json:"updated_at"`
}

var analysisStateMu sync.Mutex

func SaveAnalysisState(state *AnalysisState) error {
	analysisStateMu.Lock()
	defer analysisStateMu.Unlock()

	state.UpdatedAt = time.Now().UTC().Format(time.RFC3339)

	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}

	tmpFile := AnalysisStateFile + ".tmp"
	if err := os.WriteFile(tmpFile, data, 0o644); err != nil {
		return err
	}

	return os.Rename(tmpFile, AnalysisStateFile)
}

func LoadAnalysisState() (*AnalysisState, error) {
	analysisStateMu.Lock()
	defer analysisStateMu.Unlock()

	data, err := os.ReadFile(AnalysisStateFile)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var state AnalysisState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, err
	}
	if state.Pairs == nil {
		state.Pairs = []SimilarPagePair{}
	}

	return &state, nil
}

func DeleteAnalysisState() error {
	analysisStateMu.Lock()
	defer analysisStateMu.Unlock()

	err := os.Remove(AnalysisStateFile)
	if os.IsNotExist(err) {
		return nil
	}

	return err
}

func GetAnalysisStateInfo() (AnalysisStateInfo, error) {
	state, err := LoadAnalysisState()
	if err != nil {
		return AnalysisStateInfo{}, err
	}
	if state == nil {
		return AnalysisStateInfo{Exists: false}, nil
	}

	return AnalysisStateInfo{
		Exists:     true,
		Paused:     state.Paused,
		Completed:  state.Completed,
		Category:   state.Category,
		PageIndex:  state.PageIndex,
		TotalPages: state.TotalPages,
		Percent:    state.Percent,
		Pairs:      len(state.Pairs),
		UpdatedAt:  state.UpdatedAt,
	}, nil
}

func GetAnalysisResults() ([]SimilarPagePair, error) {
	state, err := LoadAnalysisState()
	if err != nil {
		return nil, err
	}
	if state == nil {
		return []SimilarPagePair{}, nil
	}

	return state.Pairs, nil
}

func RemoveAnalysisPairsForPage(pageID int) error {
	state, err := LoadAnalysisState()
	if err != nil {
		return err
	}
	if state == nil {
		return nil
	}

	pairs := make([]SimilarPagePair, 0, len(state.Pairs))
	for _, pair := range state.Pairs {
		if pair.Page1Id == pageID || pair.Page2Id == pageID {
			continue
		}
		pairs = append(pairs, pair)
	}

	if len(pairs) == len(state.Pairs) {
		return nil
	}

	state.Pairs = pairs
	if !state.Completed {
		state.PageIndex = 0
		state.LastPageID = 0
	}

	return SaveAnalysisState(state)
}
