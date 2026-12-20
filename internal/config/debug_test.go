package config

import (
	"encoding/json"
	"testing"
)

func TestInfoReportsSyncProgress(t *testing.T) {
	var d Debugger
	d.SetChainInfo(1234, 0.5)

	b, err := json.Marshal(d.GetInfo())
	if err != nil {
		t.Fatal(err)
	}
	var info map[string]interface{}
	if err := json.Unmarshal(b, &info); err != nil {
		t.Fatal(err)
	}
	if info["blockHeight"] != 1234.0 || info["progress"] != 0.5 {
		t.Errorf("blockHeight = %v, progress = %v, want 1234, 0.5", info["blockHeight"], info["progress"])
	}
}
