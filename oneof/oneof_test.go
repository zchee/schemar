// Copyright 2026 The schemar Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package oneof_test

import (
	"testing"

	json "github.com/go-json-experiment/json"
	"github.com/go-json-experiment/json/jsontext"
	gocmp "github.com/google/go-cmp/cmp"
	gocmpopts "github.com/google/go-cmp/cmp/cmpopts"

	"github.com/zchee/schemar/oneof"
)

// ── Concrete test types (mirrors emitted Strategy B shape) ────────────────

// modelParams is a concrete variant type for tests (represents a "model"
// interaction request). Only known fields; strict decode rejects unknowns.
type modelParams struct {
	Type    string `json:"type"`
	ModelID string `json:"model_id"`
}

// agentParams is a concrete variant type for tests (represents an "agent"
// interaction request). Only known fields.
type agentParams struct {
	Type    string `json:"type"`
	AgentID string `json:"agent_id"`
}

// trialDecodeUnion is a Strategy B wrapper without a discriminator.
// UnmarshalJSON uses strict trial-decode via oneof.UnmarshalTrial +
// oneof.StrictUnmarshal, exactly as the emitter would generate.
type trialDecodeUnion struct {
	Model *modelParams
	Agent *agentParams
	Raw   jsontext.Value
}

func (u *trialDecodeUnion) MarshalJSON() ([]byte, error) {
	switch {
	case u.Model != nil:
		return json.Marshal(u.Model)
	case u.Agent != nil:
		return json.Marshal(u.Agent)
	default:
		if len(u.Raw) > 0 {
			return []byte(u.Raw), nil
		}
		return []byte("null"), nil
	}
}

func (u *trialDecodeUnion) UnmarshalJSON(b []byte) error {
	// Allocate targets before the trial so we can assign the winner.
	var m modelParams
	var a agentParams

	idx, err := oneof.UnmarshalTrial(b, []func([]byte) error{
		func(data []byte) error { return oneof.StrictUnmarshal(data, &m) },
		func(data []byte) error { return oneof.StrictUnmarshal(data, &a) },
	})
	if err != nil {
		return err
	}
	switch idx {
	case 0:
		u.Model = &m
	case 1:
		u.Agent = &a
	default:
		// No variant matched; retain raw bytes.
		u.Raw = b
	}
	return nil
}

// TestStrategyADiagnostic verifies the FIXME constant matches the
// canonical form checked by the emitter template.
func TestStrategyADiagnostic(t *testing.T) {
	t.Parallel()
	const want = "// FIXME: oneOf with primitives — type-safe Strategy B unavailable; using any."
	if diff := gocmp.Diff(want, oneof.StrategyADiagnostic); diff != "" {
		t.Errorf("StrategyADiagnostic mismatch (-want +got):\n%s", diff)
	}
}

// ── Strategy B trial-decode union tests ──────────────────────────────────

// TestTrialDecodeUnion_Unmarshal verifies that a Strategy B trial-decode union
// selects the first variant whose strict decoder accepts the input, and retains
// the raw bytes when every strict decoder rejects the object.
func TestTrialDecodeUnion_Unmarshal(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		input     []byte
		wantModel *modelParams
		wantAgent *agentParams
		wantRaw   bool
	}{
		"model fields present → Model populated": {
			input:     []byte(`{"type":"model","model_id":"m-trial"}`),
			wantModel: &modelParams{Type: "model", ModelID: "m-trial"},
		},
		"agent fields present → Agent populated": {
			input:     []byte(`{"type":"agent","agent_id":"a-trial"}`),
			wantAgent: &agentParams{Type: "agent", AgentID: "a-trial"},
		},
		"unknown fields → raw retained (strict mode rejects both)": {
			// Has neither model_id nor agent_id; strict unmarshal rejects both.
			// Actually, strict mode will reject *any* unknown field, so an
			// object with only unknown fields will fail all decoders → raw.
			input:   []byte(`{"completely":"unknown","x":99}`),
			wantRaw: true,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var u trialDecodeUnion
			if err := json.Unmarshal(tc.input, &u); err != nil {
				t.Fatalf("Unmarshal() unexpected error: %v", err)
			}
			if diff := gocmp.Diff(tc.wantModel, u.Model, gocmpopts.EquateEmpty()); diff != "" {
				t.Errorf("Model mismatch (-want +got):\n%s", diff)
			}
			if diff := gocmp.Diff(tc.wantAgent, u.Agent, gocmpopts.EquateEmpty()); diff != "" {
				t.Errorf("Agent mismatch (-want +got):\n%s", diff)
			}
			if tc.wantRaw && len(u.Raw) == 0 {
				t.Error("expected Raw to be retained but it is empty")
			}
			if !tc.wantRaw && len(u.Raw) > 0 {
				t.Errorf("expected Raw to be empty but got: %s", u.Raw)
			}
		})
	}
}

// TestRawRetained_MarshalRoundtrip verifies that a union where no variant
// matched retains and re-emits the raw bytes faithfully.
func TestRawRetained_MarshalRoundtrip(t *testing.T) {
	t.Parallel()

	original := []byte(`{"type":"future","new_field":"value","count":42}`)

	var u trialDecodeUnion
	if err := json.Unmarshal(original, &u); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if len(u.Raw) == 0 {
		t.Fatal("expected Raw to be populated when no variant matched")
	}

	// Re-marshal should reproduce the raw bytes.
	out, err := json.Marshal(&u)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	// Canonicalize both before comparing to ignore whitespace differences.
	wantVal := jsontext.Value(original)
	gotVal := jsontext.Value(out)
	if err := wantVal.Canonicalize(); err != nil {
		t.Fatalf("canonicalize want: %v", err)
	}
	if err := gotVal.Canonicalize(); err != nil {
		t.Fatalf("canonicalize got: %v", err)
	}
	if diff := gocmp.Diff(string(wantVal), string(gotVal)); diff != "" {
		t.Errorf("raw round-trip mismatch (-want +got):\n%s", diff)
	}
}

// TestUnmarshalTrial_AllFail verifies -1 is returned when every decoder
// rejects the data.
func TestUnmarshalTrial_AllFail(t *testing.T) {
	t.Parallel()

	data := []byte(`{"completely":"unknown","x":99}`)

	var m modelParams
	var a agentParams

	idx, err := oneof.UnmarshalTrial(data, []func([]byte) error{
		func(b []byte) error { return oneof.StrictUnmarshal(b, &m) },
		func(b []byte) error { return oneof.StrictUnmarshal(b, &a) },
	})
	if err != nil {
		t.Fatalf("UnmarshalTrial: unexpected error: %v", err)
	}
	if idx != -1 {
		t.Errorf("expected idx=-1, got %d", idx)
	}
}

// TestUnmarshalTrial_FirstWins verifies that the first matching decoder wins.
func TestUnmarshalTrial_FirstWins(t *testing.T) {
	t.Parallel()

	data := []byte(`{"type":"model","model_id":"m-1"}`)

	var m modelParams
	var a agentParams

	idx, err := oneof.UnmarshalTrial(data, []func([]byte) error{
		func(b []byte) error { return oneof.StrictUnmarshal(b, &m) },
		func(b []byte) error { return oneof.StrictUnmarshal(b, &a) },
	})
	if err != nil {
		t.Fatalf("UnmarshalTrial: unexpected error: %v", err)
	}
	if idx != 0 {
		t.Errorf("expected idx=0 (first decoder wins), got %d", idx)
	}
	if m.ModelID != "m-1" {
		t.Errorf("expected ModelID=m-1, got %q", m.ModelID)
	}
}
