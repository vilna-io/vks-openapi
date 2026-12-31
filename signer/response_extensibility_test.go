package signer

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/vilna-io/vks-openapi/signer/oas"
)

func TestTransactionResponseDiscardsFutureFields(t *testing.T) {
	raw, err := os.ReadFile("testdata/refused_transaction_example.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fixtures); err != nil {
		t.Fatal(err)
	}
	var item map[string]any
	if err := json.Unmarshal(fixtures["normal"], &item); err != nil {
		t.Fatal(err)
	}
	// Exercise the actual envelope, record, array and discriminator decoders.
	var addFuture func(any)
	addFuture = func(value any) {
		switch value := value.(type) {
		case map[string]any:
			for _, child := range value {
				addFuture(child)
			}
			value["future_field"] = map[string]any{"enabled": true}
		case []any:
			for _, child := range value {
				addFuture(child)
			}
		}
	}
	body := map[string]any{"items": []any{item}, "pager": map[string]any{"limit": 10, "page": 1, "order_by": "created_at", "desc": false, "total": 1, "total_pages": 1}}
	want, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	addFuture(body)
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	var response oas.ListTransactionsResponse
	if err := json.Unmarshal(encoded, &response); err != nil {
		t.Fatal(err)
	}
	if err := response.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(response.Items) != 1 {
		t.Fatal("expected one transaction")
	}
	encoded, err = json.Marshal(&response)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(genericJSON(t, want), genericJSON(t, encoded)) {
		t.Fatal("known response fields changed")
	}
	if bytes.Contains(encoded, []byte("future_field")) {
		t.Fatal("unknown fields survived encoding")
	}

	// Opening records must preserve required fields and known-field types.
	for _, change := range []func(){
		func() { delete(item, "transaction_id") },
		func() { item["transaction_id"] = 42 },
	} {
		change()
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		var invalid oas.ListTransactionsResponse
		err = json.Unmarshal(encoded, &invalid)
		if err == nil {
			err = invalid.Validate()
		}
		if err == nil {
			t.Fatal("invalid known field accepted")
		}
	}
}

const vaultFixture = `{
	"vault_id": "019d0000-0000-7000-8000-0000000000b1",
	"state": "accepted",
	"vault_hash": "sha256:` + "5555555555555555555555555555555555555555555555555555555555555555" + `",
	"participants": [{
		"signer_id": "019d0000-0000-7000-8000-0000000000b2",
		"seat": "urn:vks:signer:019d0000-0000-7000-8000-0000000000b2",
		"required": true,
		"identity_fingerprint": "sha256:` + "6666666666666666666666666666666666666666666666666666666666666666" + `",
		"encryption_fingerprint": "sha256:` + "7777777777777777777777777777777777777777777777777777777777777777" + `"
	}],
	"access_rule": {"required_signer_ids": ["019d0000-0000-7000-8000-0000000000b2"], "additional_signer_ids": [], "threshold_k": 0},
	"received_at": "2026-12-01T00:00:00Z",
	"sequence": 1,
	"own_seat": "urn:vks:signer:019d0000-0000-7000-8000-0000000000b2",
	"membership": "member",
	"replacement_in_progress": false,
	"version_conflict": false,
	"removal_record": {"vault_hash": "sha256:` + "9999999999999999999999999999999999999999999999999999999999999999" + `", "recorded_at": "2026-12-03T00:00:00Z"},
	"removal_offers": [{
		"vault_hash": "sha256:` + "9999999999999999999999999999999999999999999999999999999999999999" + `",
		"previous_vault_hash": "sha256:` + "5555555555555555555555555555555555555555555555555555555555555555" + `",
		"sequence": 2,
		"received_at": "2026-12-03T00:00:00Z",
		"seats": []
	}]
}`

// Invitation and Vault records, and every record nested in them, decode with
// unknown members present and drop them on re-encoding.
func TestInvitationAndVaultResponsesDiscardFutureFields(t *testing.T) {
	var invitation map[string]any
	if err := json.Unmarshal([]byte(invitationFixture), &invitation); err != nil {
		t.Fatal(err)
	}
	// Reach the optional nested records too.
	seat := invitation["seats"].([]any)[0].(map[string]any)
	seat["previous_holder"] = seat["holder"]
	invitation["decision"] = "accepted"
	invitation["decided_at"] = "2026-12-01T01:00:00Z"
	invitation["expiry_notice"] = map[string]any{"received_at": "2026-12-02T00:10:00Z", "accepted_by": []any{"019d0000-0000-7000-8000-0000000000a4"}}
	invitation["revocable_from"] = "2026-12-02T00:20:00Z"
	var vault map[string]any
	if err := json.Unmarshal([]byte(vaultFixture), &vault); err != nil {
		t.Fatal(err)
	}
	vault["removal_offers"].([]any)[0].(map[string]any)["seats"] = invitation["seats"]
	pager := map[string]any{"limit": 10, "page": 1, "order_by": "received_at", "desc": true, "total": 1, "total_pages": 1}

	for _, tc := range []struct {
		name   string
		body   map[string]any
		decode func([]byte) (any, error)
	}{
		{"invitations", map[string]any{"items": []any{invitation}, "pager": pager}, func(b []byte) (any, error) {
			var r oas.ListInvitationsResponse
			if err := json.Unmarshal(b, &r); err != nil {
				return nil, err
			}
			return &r, r.Validate()
		}},
		{"vaults", map[string]any{"items": []any{vault}, "pager": pager}, func(b []byte) (any, error) {
			var r oas.ListVaultsResponse
			if err := json.Unmarshal(b, &r); err != nil {
				return nil, err
			}
			return &r, r.Validate()
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want, err := json.Marshal(tc.body)
			if err != nil {
				t.Fatal(err)
			}
			var future map[string]any
			if err := json.Unmarshal(want, &future); err != nil {
				t.Fatal(err)
			}
			addFutureFields(future)
			encoded, err := json.Marshal(future)
			if err != nil {
				t.Fatal(err)
			}
			response, err := tc.decode(encoded)
			if err != nil {
				t.Fatalf("future fields refused: %v", err)
			}
			roundtrip, err := json.Marshal(response)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(roundtrip, []byte("future_field")) {
				t.Fatal("unknown fields survived encoding")
			}
			if !reflect.DeepEqual(genericJSON(t, want), genericJSON(t, roundtrip)) {
				t.Fatalf("known response fields changed:\nwant %s\ngot  %s", want, roundtrip)
			}
		})
	}
}

func addFutureFields(value any) {
	switch value := value.(type) {
	case map[string]any:
		for _, child := range value {
			addFutureFields(child)
		}
		value["future_field"] = map[string]any{"enabled": true}
	case []any:
		for _, child := range value {
			addFutureFields(child)
		}
	}
}

// Response vocabularies that grow decode an unknown value instead of
// refusing the whole response.
func TestGrowingResponseVocabulariesAcceptUnknownValues(t *testing.T) {
	account := `{
		"account_id": "019d0000-0000-7000-8000-0000000000c1",
		"vault_id": "019d0000-0000-7000-8000-0000000000b1",
		"address_format": "ton-v5r1",
		"chain_family": "ton",
		"suite": "cb-mpc/eddsa-mp-ac/v1",
		"key_epoch": 0,
		"state": "frozen",
		"created_at": "2026-12-01T00:00:00Z",
		"updated_at": "2026-12-01T00:00:00Z"
	}`
	var decodedAccount oas.Account
	if err := json.Unmarshal([]byte(account), &decodedAccount); err != nil {
		t.Fatalf("account with unknown values refused: %v", err)
	}
	if err := decodedAccount.Validate(); err != nil {
		t.Fatalf("account with unknown values refused: %v", err)
	}
	if decodedAccount.State != "frozen" || decodedAccount.ChainFamily != "ton" || decodedAccount.AddressFormat != "ton-v5r1" {
		t.Fatalf("unknown values changed: %+v", decodedAccount)
	}

	var vault map[string]any
	if err := json.Unmarshal([]byte(vaultFixture), &vault); err != nil {
		t.Fatal(err)
	}
	vault["state"] = "archived"
	wire, err := json.Marshal(vault)
	if err != nil {
		t.Fatal(err)
	}
	var decodedVault oas.Vault
	if err := json.Unmarshal(wire, &decodedVault); err != nil {
		t.Fatalf("vault with an unknown state refused: %v", err)
	}
	if err := decodedVault.Validate(); err != nil {
		t.Fatalf("vault with an unknown state refused: %v", err)
	}
	if decodedVault.State != "archived" {
		t.Fatalf("unknown vault state changed: %q", decodedVault.State)
	}
}
