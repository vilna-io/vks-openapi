package signer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/vilna-io/vks-openapi/signer/oas"
)

// TestGeneratedTransactionViewRoundTripsTheContractFixtures checks that
// generated types preserve the supported transaction views. The outer family
// discriminator and nested action kind must each appear exactly once.
// The first-sponsored-action case also carries a populated authorization
// hint on a top-level action rather than a sponsor envelope.
//
// Each case goes through the whole path a real consumer takes: decode into the
// generated TransactionView union, pass the generated Validate() (patterns,
// enums, the family/kind/mode discriminators, the required `built`), and
// re-encode. The re-encoded bytes are then checked two ways — key-and-value
// equality against the original, and a byte-level scan for a key written twice
// in one object.
//
// That second check is the whole point. Round 1 compared maps, and a map
// cannot see this defect: encoding/json keeps the last of two identical keys,
// so a body emitting `"family"` twice decodes into exactly the map a correct
// body does. The duplicate shipped through a green test.
func TestGeneratedTransactionViewRoundTripsTheContractFixtures(t *testing.T) {
	for _, fixture := range []struct {
		file  string
		cases []string
	}{
		{
			file: "testdata/evm_view_example.json",
			cases: []string{
				"transfer",
				"erc20_transfer",
				"erc20_transfer_sponsored_first_use",
				"erc20_approve",
				"delegation",
				"sponsor_envelope",
				"sponsor_delegation",
			},
		},
		{file: "testdata/tron_view_example.json", cases: []string{"transfer", "contract_call", "trc20_transfer", "account_create", "stake", "delegate_resource", "undelegate_resource", "unstake", "withdraw_unstaked"}},
		{file: "testdata/bitcoin_view_example.json", cases: []string{"transfer", "transaction"}},
	} {
		raw, err := os.ReadFile(fixture.file)
		if err != nil {
			t.Fatalf("read %s: %v", fixture.file, err)
		}

		var doc map[string]json.RawMessage
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatalf("unmarshal %s: %v", fixture.file, err)
		}

		for _, name := range fixture.cases {
			caseJSON, ok := doc[name]
			if !ok {
				t.Fatalf("%s is missing case %q", fixture.file, name)
			}
			t.Run(fixture.file+"/"+name, func(t *testing.T) {
				var view oas.TransactionView
				if err := json.Unmarshal(caseJSON, &view); err != nil {
					t.Fatalf("decode %s into oas.TransactionView: %v", name, err)
				}
				if err := view.Validate(); err != nil {
					t.Fatalf("validate %s: %v", name, err)
				}

				encoded, err := json.Marshal(&view)
				if err != nil {
					t.Fatalf("encode %s back from oas.TransactionView: %v", name, err)
				}

				requireNoDuplicateKeys(t, encoded)

				want := genericJSON(t, caseJSON)
				got := genericJSON(t, encoded)
				if !reflect.DeepEqual(want, got) {
					t.Errorf("%s round trip changed keys or values:\noriginal: %s\nre-encoded: %s", name, caseJSON, encoded)
				}
			})
		}
	}
}

// TestEVMTransactionViewRejectsContractViolations checks required fields and
// action-specific payment/build shapes. Sponsor views describe funding only;
// their inner business calls are not part of this HTTP contract.
//
// Each negative case changes one field from an otherwise valid fixture,
// isolating the constraint that must reject it.
func TestEVMTransactionViewRejectsContractViolations(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  string
	}{
		{
			name: "view missing built",
			raw: `{
				"family": "evm",
				"action": {
					"kind": "transfer",
					"chain_id": "11155111",
					"payment": {
						"mode": "self",
						"nonce": "5",
						"gas_limit": "21000",
						"max_fee_per_gas": "20000000000",
						"max_priority_fee_per_gas": "1000000000"
					},
					"event": {
						"to": "0x222222222222222222222222222222222222bbbb",
						"value": "1000000000000000000"
					}
				}
			}`,
		},
		{
			name: "delegation with a self payment",
			raw: `{
				"family": "evm",
				"action": {
					"kind": "delegation",
					"chain_id": "11155111",
					"payment": {
						"mode": "self",
						"nonce": "2",
						"gas_limit": "21000",
						"max_fee_per_gas": "20000000000",
						"max_priority_fee_per_gas": "1000000000"
					},
					"event": {
						"account_nonce": "2"
					},
					"built": null
				}
			}`,
		},
		{
			// Sponsor envelopes always broadcast, so built must be non-null.
			name: "sponsor_envelope with action.built null",
			raw: `{
				"family": "evm",
				"action": {
					"kind": "sponsor_envelope",
					"chain_id": "11155111",
					"payment": {
						"mode": "self",
						"nonce": "3",
						"gas_limit": "150000",
						"max_fee_per_gas": "30000000000",
						"max_priority_fee_per_gas": "1000000000"
					},
					"event": {
						"to": "0x666666666666666666666666666666666666ffff",
						"inner": {
							"kind": "erc20_transfer",
							"chain_id": "11155111",
							"payment": {
								"mode": "sponsored",
								"sponsor": "0x333333333333333333333333333333333333cccc",
								"delegate_nonce": "0",
								"authorization": {
									"delegate": "0x444444444444444444444444444444444444dddd",
									"account_nonce": "1"
								}
							},
							"event": {
								"token": "0x111111111111111111111111111111111111aaaa",
								"to": "0x222222222222222222222222222222222222bbbb",
								"amount": "25000000"
							},
							"built": null
						},
						"authorization": {
							"chain_id": "11155111",
							"delegate": "0x444444444444444444444444444444444444dddd",
							"nonce": "1",
							"y_parity": 0,
							"r": "0x1111111111111111111111111111111111111111111111111111111111111111",
							"s": "0x2222222222222222222222222222222222222222222222222222222222222222"
						}
					},
					"built": null
				}
			}`,
		},
		{
			// Same rule, the other envelope: `EVMSponsorDelegationView.built`
			// is also a plain, non-nullable `EVMBuiltTransaction` now.
			name: "sponsor_delegation with action.built null",
			raw: `{
				"family": "evm",
				"action": {
					"kind": "sponsor_delegation",
					"chain_id": "11155111",
					"payment": {
						"mode": "self",
						"nonce": "4",
						"gas_limit": "80000",
						"max_fee_per_gas": "30000000000",
						"max_priority_fee_per_gas": "1000000000"
					},
					"event": {
						"to": "0x222222222222222222222222222222222222bbbb",
						"authorization": {
							"chain_id": "11155111",
							"delegate": "0x0000000000000000000000000000000000000000",
							"nonce": "2",
							"y_parity": 1,
							"r": "0x1111111111111111111111111111111111111111111111111111111111111111",
							"s": "0x2222222222222222222222222222222222222222222222222222222222222222"
						}
					},
					"built": null
				}
			}`,
		},
		{
			// The other direction: `EVMDelegationView.built` is now pinned
			// `type: "null"` — a real `EVMBuiltTransaction` object here must
			// fail, not be silently accepted by the retired `oneOf`.
			name: "delegation with a populated action.built",
			raw: `{
				"family": "evm",
				"action": {
					"kind": "delegation",
					"chain_id": "11155111",
					"payment": null,
					"event": {
						"account_nonce": "2"
					},
					"built": {
						"type": 2,
						"to": "0x222222222222222222222222222222222222bbbb",
						"value": "1000000000000000000",
						"calldata": "0x",
						"nonce": "5",
						"gas_limit": "21000",
						"max_fee_per_gas": "20000000000",
						"max_priority_fee_per_gas": "1000000000",
						"authorization_list": []
					}
				}
			}`,
		},
		{
			// The tuple's required set is
			// [chain_id, delegate, nonce, y_parity, r, s] -- missing s must be
			// refused.
			name: "sponsor_delegation's authorization tuple is missing s",
			raw: `{
				"family": "evm",
				"action": {
					"kind": "sponsor_delegation",
					"chain_id": "11155111",
					"payment": {
						"mode": "self",
						"nonce": "4",
						"gas_limit": "80000",
						"max_fee_per_gas": "30000000000",
						"max_priority_fee_per_gas": "1000000000"
					},
					"event": {
						"to": "0x222222222222222222222222222222222222bbbb",
						"authorization": {
							"chain_id": "11155111",
							"delegate": "0x0000000000000000000000000000000000000000",
							"nonce": "2",
							"y_parity": 1,
							"r": "0x1111111111111111111111111111111111111111111111111111111111111111"
						}
					},
					"built": {
						"type": 4,
						"to": "0x222222222222222222222222222222222222bbbb",
						"value": "0",
						"calldata": "0x",
						"nonce": "4",
						"gas_limit": "80000",
						"max_fee_per_gas": "30000000000",
						"max_priority_fee_per_gas": "1000000000",
						"authorization_list": [
							{
								"chain_id": "11155111",
								"delegate": "0x0000000000000000000000000000000000000000",
								"nonce": "2",
								"y_parity": 1,
								"r": "0x1111111111111111111111111111111111111111111111111111111111111111",
								"s": "0x2222222222222222222222222222222222222222222222222222222222222222"
							}
						]
					}
				}
			}`,
		},
		{
			// y_parity's enum is [0, 1] -- 2 must be refused,
			// not coerced or ignored.
			name: "sponsor_delegation's authorization tuple has y_parity 2",
			raw: `{
				"family": "evm",
				"action": {
					"kind": "sponsor_delegation",
					"chain_id": "11155111",
					"payment": {
						"mode": "self",
						"nonce": "4",
						"gas_limit": "80000",
						"max_fee_per_gas": "30000000000",
						"max_priority_fee_per_gas": "1000000000"
					},
					"event": {
						"to": "0x222222222222222222222222222222222222bbbb",
						"authorization": {
							"chain_id": "11155111",
							"delegate": "0x0000000000000000000000000000000000000000",
							"nonce": "2",
							"y_parity": 2,
							"r": "0x1111111111111111111111111111111111111111111111111111111111111111",
							"s": "0x2222222222222222222222222222222222222222222222222222222222222222"
						}
					},
					"built": {
						"type": 4,
						"to": "0x222222222222222222222222222222222222bbbb",
						"value": "0",
						"calldata": "0x",
						"nonce": "4",
						"gas_limit": "80000",
						"max_fee_per_gas": "30000000000",
						"max_priority_fee_per_gas": "1000000000",
						"authorization_list": [
							{
								"chain_id": "11155111",
								"delegate": "0x0000000000000000000000000000000000000000",
								"nonce": "2",
								"y_parity": 1,
								"r": "0x1111111111111111111111111111111111111111111111111111111111111111",
								"s": "0x2222222222222222222222222222222222222222222222222222222222222222"
							}
						]
					}
				}
			}`,
		},
		{
			// r's pattern is ^0x[0-9a-fA-F]{64}$ -- a short
			// value must be refused.
			name: "sponsor_delegation's authorization tuple has a short r",
			raw: `{
				"family": "evm",
				"action": {
					"kind": "sponsor_delegation",
					"chain_id": "11155111",
					"payment": {
						"mode": "self",
						"nonce": "4",
						"gas_limit": "80000",
						"max_fee_per_gas": "30000000000",
						"max_priority_fee_per_gas": "1000000000"
					},
					"event": {
						"to": "0x222222222222222222222222222222222222bbbb",
						"authorization": {
							"chain_id": "11155111",
							"delegate": "0x0000000000000000000000000000000000000000",
							"nonce": "2",
							"y_parity": 1,
							"r": "0x1111",
							"s": "0x2222222222222222222222222222222222222222222222222222222222222222"
						}
					},
					"built": {
						"type": 4,
						"to": "0x222222222222222222222222222222222222bbbb",
						"value": "0",
						"calldata": "0x",
						"nonce": "4",
						"gas_limit": "80000",
						"max_fee_per_gas": "30000000000",
						"max_priority_fee_per_gas": "1000000000",
						"authorization_list": [
							{
								"chain_id": "11155111",
								"delegate": "0x0000000000000000000000000000000000000000",
								"nonce": "2",
								"y_parity": 1,
								"r": "0x1111111111111111111111111111111111111111111111111111111111111111",
								"s": "0x2222222222222222222222222222222222222222222222222222222222222222"
							}
						]
					}
				}
			}`,
		},
		{
			// Same pattern, s, and the other direction: too long.
			name: "sponsor_delegation's authorization tuple has a long s",
			raw: `{
				"family": "evm",
				"action": {
					"kind": "sponsor_delegation",
					"chain_id": "11155111",
					"payment": {
						"mode": "self",
						"nonce": "4",
						"gas_limit": "80000",
						"max_fee_per_gas": "30000000000",
						"max_priority_fee_per_gas": "1000000000"
					},
					"event": {
						"to": "0x222222222222222222222222222222222222bbbb",
						"authorization": {
							"chain_id": "11155111",
							"delegate": "0x0000000000000000000000000000000000000000",
							"nonce": "2",
							"y_parity": 1,
							"r": "0x1111111111111111111111111111111111111111111111111111111111111111",
							"s": "0x222222222222222222222222222222222222222222222222222222222222222233"
						}
					},
					"built": {
						"type": 4,
						"to": "0x222222222222222222222222222222222222bbbb",
						"value": "0",
						"calldata": "0x",
						"nonce": "4",
						"gas_limit": "80000",
						"max_fee_per_gas": "30000000000",
						"max_priority_fee_per_gas": "1000000000",
						"authorization_list": [
							{
								"chain_id": "11155111",
								"delegate": "0x0000000000000000000000000000000000000000",
								"nonce": "2",
								"y_parity": 1,
								"r": "0x1111111111111111111111111111111111111111111111111111111111111111",
								"s": "0x2222222222222222222222222222222222222222222222222222222222222222"
							}
						]
					}
				}
			}`,
		},
		{
			// calldata's pattern is ^0x([0-9a-fA-F]{2})*$ --
			// pairs of hex digits. An odd count must be refused, not rounded or
			// padded.
			name: "transfer's built.calldata has an odd hex length",
			raw: `{
				"family": "evm",
				"action": {
					"kind": "transfer",
					"chain_id": "11155111",
					"payment": {
						"mode": "self",
						"nonce": "5",
						"gas_limit": "21000",
						"max_fee_per_gas": "20000000000",
						"max_priority_fee_per_gas": "1000000000"
					},
					"event": {
						"to": "0x222222222222222222222222222222222222bbbb",
						"value": "1000000000000000000"
					},
					"built": {
						"type": 2,
						"to": "0x222222222222222222222222222222222222bbbb",
						"value": "1000000000000000000",
						"calldata": "0xabc",
						"nonce": "5",
						"gas_limit": "21000",
						"max_fee_per_gas": "20000000000",
						"max_priority_fee_per_gas": "1000000000",
						"authorization_list": []
					}
				}
			}`,
		},
		{
			// type's enum is [2, 4] -- a value outside it
			// must be refused.
			name: "transfer's built.type is outside the enum",
			raw: `{
				"family": "evm",
				"action": {
					"kind": "transfer",
					"chain_id": "11155111",
					"payment": {
						"mode": "self",
						"nonce": "5",
						"gas_limit": "21000",
						"max_fee_per_gas": "20000000000",
						"max_priority_fee_per_gas": "1000000000"
					},
					"event": {
						"to": "0x222222222222222222222222222222222222bbbb",
						"value": "1000000000000000000"
					},
					"built": {
						"type": 3,
						"to": "0x222222222222222222222222222222222222bbbb",
						"value": "1000000000000000000",
						"calldata": "0x",
						"nonce": "5",
						"gas_limit": "21000",
						"max_fee_per_gas": "20000000000",
						"max_priority_fee_per_gas": "1000000000",
						"authorization_list": []
					}
				}
			}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var view oas.TransactionView
			err := json.Unmarshal([]byte(tc.raw), &view)
			if err == nil {
				err = view.Validate()
			}
			if err == nil {
				t.Fatalf("expected %s to fail decoding or Validate(), got nil", tc.name)
			}
		})
	}
}

// TestGeneratedTransactionRoundTripsARefusedRow checks a transaction refused
// at ingress as failed/INTENT_INVALID before a view could be computed.
// Its view and result_form are null, and its digests are empty.
//
// It follows the same path as the view round trip above -- decode into the
// generated type, Validate(), re-encode, byte-level duplicate-key scan,
// key-and-value equality -- for the two shapes a caller actually receives: a
// single `GET /transactions/{id}` response, and a `GET /transactions` page
// containing both refused and ordinary transactions.
func TestGeneratedTransactionRoundTripsARefusedRow(t *testing.T) {
	raw, err := os.ReadFile("testdata/refused_transaction_example.json")
	if err != nil {
		t.Fatalf("read testdata/refused_transaction_example.json: %v", err)
	}

	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("unmarshal testdata/refused_transaction_example.json: %v", err)
	}

	refused, ok := doc["refused"]
	if !ok {
		t.Fatal(`testdata/refused_transaction_example.json is missing case "refused"`)
	}
	normal, ok := doc["normal"]
	if !ok {
		t.Fatal(`testdata/refused_transaction_example.json is missing case "normal"`)
	}

	t.Run("TransactionResponse for a refused row", func(t *testing.T) {
		caseJSON := []byte(`{"item":` + string(refused) + `}`)

		var response oas.TransactionResponse
		if err := json.Unmarshal(caseJSON, &response); err != nil {
			t.Fatalf("decode into oas.TransactionResponse: %v", err)
		}
		if err := response.Validate(); err != nil {
			t.Fatalf("validate: %v", err)
		}
		if !response.Item.View.IsNull() {
			t.Error("a refused row's view must decode null")
		}
		if !response.Item.ResultForm.IsNull() {
			t.Error("a refused row's result_form must decode null")
		}
		if len(response.Item.Digests) != 0 {
			t.Errorf("a refused row's digests must decode empty, got %d", len(response.Item.Digests))
		}

		encoded, err := json.Marshal(&response)
		if err != nil {
			t.Fatalf("encode back from oas.TransactionResponse: %v", err)
		}

		requireNoDuplicateKeys(t, encoded)

		want := genericJSON(t, caseJSON)
		got := genericJSON(t, encoded)
		if !reflect.DeepEqual(want, got) {
			t.Errorf("round trip changed keys or values:\noriginal: %s\nre-encoded: %s", caseJSON, encoded)
		}
	})

	t.Run("ListTransactionsResponse mixing a refused row with an ordinary one", func(t *testing.T) {
		pager := `{"limit":50,"page":1,"order_by":"created_at","desc":false,"total":2,"total_pages":1}`
		caseJSON := []byte(`{"items":[` + string(refused) + `,` + string(normal) + `],"pager":` + pager + `}`)

		var response oas.ListTransactionsResponse
		if err := json.Unmarshal(caseJSON, &response); err != nil {
			t.Fatalf("decode into oas.ListTransactionsResponse: %v", err)
		}
		if err := response.Validate(); err != nil {
			t.Fatalf("validate: %v", err)
		}
		if len(response.Items) != 2 {
			t.Fatalf("expected 2 items, got %d", len(response.Items))
		}
		if !response.Items[0].View.IsNull() {
			t.Error("the refused row's view must decode null")
		}
		if response.Items[1].View.IsNull() {
			t.Error("the ordinary row's view must decode non-null")
		}

		encoded, err := json.Marshal(&response)
		if err != nil {
			t.Fatalf("encode back from oas.ListTransactionsResponse: %v", err)
		}

		requireNoDuplicateKeys(t, encoded)

		want := genericJSON(t, caseJSON)
		got := genericJSON(t, encoded)
		if !reflect.DeepEqual(want, got) {
			t.Errorf("round trip changed keys or values:\noriginal: %s\nre-encoded: %s", caseJSON, encoded)
		}
	})
}

// TestGeneratedTransactionRoundTripsTheFirstSponsoredAction checks two
// digests alongside a populated payment.sponsored.authorization: first the
// authorization tuple's digest, then the action's digest.
//
// Same path as TestGeneratedTransactionRoundTripsARefusedRow: decode into
// the generated type, Validate(), re-encode, byte-level duplicate-key scan,
// key-and-value equality.
func TestGeneratedTransactionRoundTripsTheFirstSponsoredAction(t *testing.T) {
	raw, err := os.ReadFile("testdata/sponsored_first_use_transaction_example.json")
	if err != nil {
		t.Fatalf("read testdata/sponsored_first_use_transaction_example.json: %v", err)
	}

	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("unmarshal testdata/sponsored_first_use_transaction_example.json: %v", err)
	}

	sponsoredFirstUse, ok := doc["sponsored_first_use"]
	if !ok {
		t.Fatal(`testdata/sponsored_first_use_transaction_example.json is missing case "sponsored_first_use"`)
	}

	caseJSON := []byte(`{"item":` + string(sponsoredFirstUse) + `}`)

	var response oas.TransactionResponse
	if err := json.Unmarshal(caseJSON, &response); err != nil {
		t.Fatalf("decode into oas.TransactionResponse: %v", err)
	}
	if err := response.Validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if response.Item.View.IsNull() {
		t.Error("the first sponsored action's view must decode non-null")
	}
	if len(response.Item.Digests) != 2 {
		t.Fatalf("the first sponsored action's digests must decode to 2 entries, got %d", len(response.Item.Digests))
	}
	payment := response.Item.View.Value.EVMTransactionView.Action.EVMERC20TransferView.Payment
	sponsored, ok := payment.GetEVMSponsoredPayment()
	if !ok {
		t.Fatal("the view's payment must decode as sponsored")
	}
	if sponsored.Authorization.IsNull() {
		t.Error("the first sponsored action's payment.sponsored.authorization must decode non-null")
	}

	encoded, err := json.Marshal(&response)
	if err != nil {
		t.Fatalf("encode back from oas.TransactionResponse: %v", err)
	}

	requireNoDuplicateKeys(t, encoded)

	want := genericJSON(t, caseJSON)
	got := genericJSON(t, encoded)
	if !reflect.DeepEqual(want, got) {
		t.Errorf("round trip changed keys or values:\noriginal: %s\nre-encoded: %s", caseJSON, encoded)
	}
}

// TestTransactionDigestsCountDoesNotCoupleToAuthorizationPresence documents
// a schema limitation: ogen does not support the conditional relationship
// between the digest count and payment.sponsored.authorization.
// A transaction whose payment.sponsored.authorization is null (the account
// already carries a delegate) but whose digests still lists two entries
// decodes and validates cleanly: the signer's own encoder is what actually
// keeps the count and the authorization coupled, not this contract. This
// test exists so that fact is asserted, not merely known.
func TestTransactionDigestsCountDoesNotCoupleToAuthorizationPresence(t *testing.T) {
	raw := []byte(`{
		"item": {
			"transaction_id": "018f5b3a-6b1e-7c53-9c2b-000000000006",
			"account_id": "018f5b3a-6b1e-7c53-9c2b-000000000002",
			"kind": "erc20_transfer",
			"chain_gid": "eip155:11155111",
			"view": {
				"family": "evm",
				"action": {
					"kind": "erc20_transfer",
					"chain_id": "11155111",
					"payment": {
						"mode": "sponsored",
						"sponsor": "0x333333333333333333333333333333333333cccc",
						"delegate_nonce": "5",
						"authorization": null
					},
					"event": {
						"token": "0x111111111111111111111111111111111111aaaa",
						"to": "0x222222222222222222222222222222222222bbbb",
						"amount": "10000000"
					},
					"built": null
				}
			},
			"result_form": "ingredient",
			"digests": [
				"0x6666666666666666666666666666666666666666666666666666666666666666",
				"0x7777777777777777777777777777777777777777777777777777777777777777"
			],
			"intent_hash": "sha256:8888888888888888888888888888888888888888888888888888888888888888",
			"state": "pending_decision",
			"received_at": "2026-09-10T12:00:00Z",
			"expires_at": "2026-09-10T12:05:00Z",
			"created_at": "2026-09-10T12:00:00Z",
			"updated_at": "2026-09-10T12:00:00Z"
		}
	}`)

	var response oas.TransactionResponse
	if err := json.Unmarshal(raw, &response); err != nil {
		t.Fatalf("decode into oas.TransactionResponse: %v", err)
	}
	if err := response.Validate(); err != nil {
		t.Fatalf("validate: %v -- the contract does not and cannot couple digests count to payment.sponsored.authorization, so a null authorization with two digests must still be valid", err)
	}
	if len(response.Item.Digests) != 2 {
		t.Fatalf("digests must decode to 2 entries, got %d", len(response.Item.Digests))
	}
}

// TestTransactionRejectsAMalformedDigest checks the ^0x[0-9a-f]{64}$ item
// constraint: uppercase hex must be refused, not lowercased silently.
func TestTransactionRejectsAMalformedDigest(t *testing.T) {
	raw := []byte(`{
		"item": {
			"transaction_id": "018f5b3a-6b1e-7c53-9c2b-000000000007",
			"account_id": "018f5b3a-6b1e-7c53-9c2b-000000000002",
			"kind": "transfer",
			"chain_gid": "eip155:11155111",
			"view": {
				"family": "evm",
				"action": {
					"kind": "transfer",
					"chain_id": "11155111",
					"payment": {
						"mode": "self",
						"nonce": "5",
						"gas_limit": "21000",
						"max_fee_per_gas": "20000000000",
						"max_priority_fee_per_gas": "1000000000"
					},
					"event": {
						"to": "0x222222222222222222222222222222222222bbbb",
						"value": "1000000000000000000"
					},
					"built": {
						"type": 2,
						"to": "0x222222222222222222222222222222222222bbbb",
						"value": "1000000000000000000",
						"calldata": "0x",
						"nonce": "5",
						"gas_limit": "21000",
						"max_fee_per_gas": "20000000000",
						"max_priority_fee_per_gas": "1000000000",
						"authorization_list": []
					}
				}
			},
			"result_form": "transaction",
			"digests": [
				"0x2222222222222222222222222222222222222222222222222222222222222222AA"
			],
			"intent_hash": "sha256:3333333333333333333333333333333333333333333333333333333333333333",
			"state": "pending_decision",
			"received_at": "2026-09-10T12:00:00Z",
			"expires_at": "2026-09-10T12:05:00Z",
			"created_at": "2026-09-10T12:00:00Z",
			"updated_at": "2026-09-10T12:00:00Z"
		}
	}`)

	var response oas.TransactionResponse
	err := json.Unmarshal(raw, &response)
	if err == nil {
		err = response.Validate()
	}
	if err == nil {
		t.Fatal("expected a malformed digest to fail decoding or Validate(), got nil")
	}
}

// TestTransactionEncodesNullOnlyWhenSetToNull checks the producer direction:
// response encoders do not call Validate() before encoding, so writing the
// Go zero value instead of calling SetToNull() on `oas.NilTransactionView` /
// `oas.NilResultForm` ships silently. `Transaction.encodeFields` calls
// `s.View.Encode(e)` unconditionally, and `NilTransactionView.Encode` /
// `NilResultForm.Encode` only emit `null` when their own `Null` field is
// true; the zero value has `Null == false` and a zero `Value`, which encodes
// as `{}` / `""` -- schema-invalid, and never null.
func TestTransactionEncodesNullOnlyWhenSetToNull(t *testing.T) {
	base := func() oas.Transaction {
		return oas.Transaction{
			TransactionID: uuid.MustParse("018f5b3a-6b1e-7c53-9c2b-000000000001"),
			AccountID:     uuid.MustParse("018f5b3a-6b1e-7c53-9c2b-000000000002"),
			Kind:          "transfer",
			ChainGid:      "eip155:11155111",
			IntentHash:    oas.Hash("sha256:" + strings.Repeat("1", 64)),
			State:         oas.TransactionStateFailed,
			FailureCode:   oas.NewOptString("INTENT_INVALID"),
			ReceivedAt:    time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC),
			ExpiresAt:     time.Date(2026, 9, 10, 12, 5, 0, 0, time.UTC),
			CreatedAt:     time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC),
			UpdatedAt:     time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC),
		}
	}

	t.Run("SetToNull produces a null view, a null result_form and empty digests", func(t *testing.T) {
		transaction := base()
		transaction.View.SetToNull()
		transaction.ResultForm.SetToNull()
		transaction.Digests = []string{}

		encoded, err := json.Marshal(&transaction)
		if err != nil {
			t.Fatalf("encode: %v", err)
		}

		requireNoDuplicateKeys(t, encoded)

		want := `"view":null,"result_form":null,"digests":[]`
		if !bytes.Contains(encoded, []byte(want)) {
			t.Errorf("encoded transaction does not carry %s contiguously:\n%s", want, encoded)
		}
	})

	t.Run("the zero value is NOT null -- the trap a producer must avoid", func(t *testing.T) {
		transaction := base()
		transaction.Digests = []string{}
		// No SetToNull() and no SetTo(): the Go zero value of
		// NilTransactionView / NilResultForm a producer reaches by forgetting
		// the call this row's refusal requires.

		encoded, err := json.Marshal(&transaction)
		if err != nil {
			t.Fatalf("encode: %v", err)
		}

		var doc map[string]json.RawMessage
		if err := json.Unmarshal(encoded, &doc); err != nil {
			t.Fatalf("unmarshal encoded transaction: %v", err)
		}
		if string(doc["view"]) == "null" {
			t.Error("the zero-value NilTransactionView{} encoded null -- SetToNull() must be required to reach it")
		}
		if string(doc["result_form"]) == "null" {
			t.Error("the zero-value NilResultForm{} encoded null -- SetToNull() must be required to reach it")
		}
	})
}

// requireNoDuplicateKeys fails when any JSON object anywhere in `raw` names the
// same key twice. It walks the token stream rather than unmarshalling into a
// map, because a map is exactly what hides this defect: encoding/json keeps the
// last of two identical keys, so `{"family":"evm","family":"evm"}` and
// `{"family":"evm"}` compare equal once decoded.
func requireNoDuplicateKeys(t *testing.T, raw []byte) {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := walkJSONForDuplicateKeys(dec, "$"); err != nil {
		t.Fatalf("duplicate JSON key in %s: %v", raw, err)
	}
}

// walkJSONForDuplicateKeys consumes exactly one JSON value from dec, checking
// every object it contains for a repeated key. `path` names where a failure is,
// so a duplicate deep inside `action.event.inner` reports as such.
func walkJSONForDuplicateKeys(dec *json.Decoder, path string) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return nil // a scalar: nothing to check
	}
	switch delim {
	case '{':
		seen := make(map[string]struct{})
		for dec.More() {
			keyTok, err := dec.Token()
			if err != nil {
				return err
			}
			key, ok := keyTok.(string)
			if !ok {
				return fmt.Errorf("%s: object key is not a string", path)
			}
			if _, duplicate := seen[key]; duplicate {
				return fmt.Errorf("%s.%s is written twice in the same object", path, key)
			}
			seen[key] = struct{}{}
			if err := walkJSONForDuplicateKeys(dec, path+"."+key); err != nil {
				return err
			}
		}
	case '[':
		for i := 0; dec.More(); i++ {
			if err := walkJSONForDuplicateKeys(dec, fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
	}
	_, err = dec.Token() // the closing delimiter
	return err
}

// genericJSON decodes JSON into the generic map/slice/scalar shape
// encoding/json produces for interface{}, so two documents can be compared by
// keys and values regardless of ordering. Duplicate keys are invisible here by
// construction — requireNoDuplicateKeys is what covers them.
func genericJSON(t *testing.T, data []byte) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatalf("decode into generic JSON: %v", err)
	}
	return v
}

// Response variants ignore future properties while retaining their known family/kind.
func TestTransactionViewAcceptsFutureFields(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  string
	}{
		{
			name: "action repeating family",
			raw: `{
				"family": "evm",
				"action": {
					"family": "evm",
					"kind": "transfer",
					"chain_id": "11155111",
					"payment": {
						"mode": "self",
						"nonce": "5",
						"gas_limit": "21000",
						"max_fee_per_gas": "20000000000",
						"max_priority_fee_per_gas": "1000000000"
					},
					"event": {
						"to": "0x222222222222222222222222222222222222bbbb",
						"value": "1000000000000000000"
					},
					"built": null
				}
			}`,
		},
		{
			name: "tron view carrying an evm sponsored payment block",
			raw: `{
				"family": "tron",
				"ref_block_bytes": "1234",
				"ref_block_hash": "0011223344556677",
				"timestamp_unix_ms": 1757404740000,
				"action": {"kind": "transfer", "to": "TJdhciHfT8rDTttqDAwA9cinMaxm1JkvNw", "amount": "10000000", "fee_limit": "1000000"},
				"expiration_unix_ms": 1757404800000,
				"network": "Nile (tron:3448148188)",
				"payment": {
					"mode": "sponsored",
					"sponsor": "0x333333333333333333333333333333333333cccc",
					"delegate_nonce": "0"
				}
			}`,
		},
		{
			name: "bitcoin view carrying an evm sponsored payment block",
			raw: `{
				"family": "bitcoin",
				"action": {
					"kind": "transfer", "version": 2, "lock_time": 0,
					"inputs": [{
						"txid": "2fd86fb5aa7c1f2e3d4c5b6a798877665544332211009988776655443322110f",
						"vout": 0, "amount": "150000",
						"script_pubkey": "0014212a45c78f3ff88d4aa9494104093d82e7e99dfb",
						"sequence": 4294967295
					}],
					"outputs": [{"address": null, "amount": "120000", "script_pubkey": ""}],
					"fee": "300", "vsize": 110
				},
				"network": "testnet4 (bip122:00000000da84f2bafbbc53dee25a72ae)",
				"payment": {
					"mode": "sponsored",
					"sponsor": "0x333333333333333333333333333333333333cccc",
					"delegate_nonce": "0"
				}
			}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var view oas.TransactionView
			if err := json.Unmarshal([]byte(tc.raw), &view); err != nil {
				t.Fatal(err)
			}
			if err := view.Validate(); err != nil {
				t.Fatal(err)
			}
			encoded, err := json.Marshal(&view)
			if err != nil {
				t.Fatal(err)
			}
			requireNoDuplicateKeys(t, encoded)
			if tc.name == "action repeating family" {
				if bytes.Count(encoded, []byte(`"family"`)) != 1 {
					t.Fatal("unknown action family survived encoding")
				}
			} else if bytes.Contains(encoded, []byte(`"payment"`)) {
				t.Fatal("unknown payment survived encoding")
			}
		})
	}
}

func tronViewFixtures(t *testing.T) map[string]json.RawMessage {
	t.Helper()
	raw, err := os.ReadFile("testdata/tron_view_example.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fixtures); err != nil {
		t.Fatal(err)
	}
	delete(fixtures, "note")
	return fixtures
}

func TestTronTransactionViewRejectsInvalidActions(t *testing.T) {
	for name, raw := range tronViewFixtures(t) {
		var original map[string]any
		if err := json.Unmarshal(raw, &original); err != nil {
			t.Fatal(err)
		}
		action := original["action"].(map[string]any)
		mutations := map[string]func(map[string]any){
			"missing action":          func(v map[string]any) { delete(v, "action") },
			"null action":             func(v map[string]any) { v["action"] = nil },
			"unknown kind":            func(v map[string]any) { v["action"].(map[string]any)["kind"] = "future" },
			"unsafe expiration":       func(v map[string]any) { v["expiration_unix_ms"] = int64(9007199254740992) },
			"missing ref block bytes": func(v map[string]any) { delete(v, "ref_block_bytes") },
			"missing ref block hash":  func(v map[string]any) { delete(v, "ref_block_hash") },
			"missing timestamp":       func(v map[string]any) { delete(v, "timestamp_unix_ms") },
			"unsafe timestamp":        func(v map[string]any) { v["timestamp_unix_ms"] = int64(9007199254740992) },
			"old flat": func(v map[string]any) {
				for k, x := range v["action"].(map[string]any) {
					if k != "kind" {
						v[k] = x
					}
				}
				delete(v, "action")
			},
		}
		for field := range action {
			field := field
			mutations["missing "+field] = func(v map[string]any) { delete(v["action"].(map[string]any), field) }
			if field == "amount" || field == "fee_limit" {
				values := []any{12, "-1", "1.2", "1e3"}
				if name != "transfer" {
					values = append(values, "01", "0", strings.Repeat("1", 79))
				}
				for i, value := range values {
					value := value
					mutations[fmt.Sprintf("invalid %s %d", field, i)] = func(v map[string]any) { v["action"].(map[string]any)[field] = value }
				}
			}
		}
		if _, ok := action["resource"]; ok {
			mutations["invalid resource"] = func(v map[string]any) { v["action"].(map[string]any)["resource"] = "cpu" }
		}
		for mutation, change := range mutations {
			t.Run(name+"/"+mutation, func(t *testing.T) {
				var value map[string]any
				if err := json.Unmarshal(raw, &value); err != nil {
					t.Fatal(err)
				}
				change(value)
				encoded, err := json.Marshal(value)
				if err != nil {
					t.Fatal(err)
				}
				var view oas.TransactionView
				err = json.Unmarshal(encoded, &view)
				if err == nil {
					err = view.Validate()
				}
				if err == nil {
					t.Fatalf("invalid action accepted: %s", encoded)
				}
			})
		}
	}
}

func TestTronActionResponsesDiscardFutureFields(t *testing.T) {
	for name, raw := range tronViewFixtures(t) {
		t.Run(name, func(t *testing.T) {
			var value map[string]any
			if err := json.Unmarshal(raw, &value); err != nil {
				t.Fatal(err)
			}
			value["future_field"] = map[string]any{"enabled": true}
			value["action"].(map[string]any)["future_field"] = map[string]any{"enabled": true}
			encoded, err := json.Marshal(value)
			if err != nil {
				t.Fatal(err)
			}
			var view oas.TransactionView
			if err := json.Unmarshal(encoded, &view); err != nil {
				t.Fatal(err)
			}
			if err := view.Validate(); err != nil {
				t.Fatal(err)
			}
			encoded, err = json.Marshal(&view)
			if err != nil {
				t.Fatal(err)
			}
			requireNoDuplicateKeys(t, encoded)
			if !reflect.DeepEqual(genericJSON(t, raw), genericJSON(t, encoded)) {
				t.Fatalf("known facts changed or future fields survived: %s", encoded)
			}
		})
	}
}

func TestBitcoinViewRequiresCompleteTechnicalFacts(t *testing.T) {
	raw, err := os.ReadFile("testdata/bitcoin_view_example.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fixtures); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"transfer", "transaction"} {
		mutations := map[string]func(map[string]any){
			"missing version":   func(v map[string]any) { delete(v["action"].(map[string]any), "version") },
			"missing lock_time": func(v map[string]any) { delete(v["action"].(map[string]any), "lock_time") },
			"missing sequence": func(v map[string]any) {
				delete(v["action"].(map[string]any)["inputs"].([]any)[0].(map[string]any), "sequence")
			},
			"missing output address": func(v map[string]any) {
				delete(v["action"].(map[string]any)["outputs"].([]any)[0].(map[string]any), "address")
			},
			"missing output script": func(v map[string]any) {
				delete(v["action"].(map[string]any)["outputs"].([]any)[0].(map[string]any), "script_pubkey")
			},
			"missing fee":      func(v map[string]any) { delete(v["action"].(map[string]any), "fee") },
			"missing vsize":    func(v map[string]any) { delete(v["action"].(map[string]any), "vsize") },
			"zero vsize":       func(v map[string]any) { v["action"].(map[string]any)["vsize"] = 0 },
			"oversized vsize":  func(v map[string]any) { v["action"].(map[string]any)["vsize"] = 100001 },
			"version overflow": func(v map[string]any) { v["action"].(map[string]any)["version"] = int64(2147483648) },
			"sequence overflow": func(v map[string]any) {
				v["action"].(map[string]any)["inputs"].([]any)[0].(map[string]any)["sequence"] = int64(4294967296)
			},
			"unknown kind": func(v map[string]any) { v["action"].(map[string]any)["kind"] = "future" },
		}
		for name, mutate := range mutations {
			t.Run(kind+"/"+name, func(t *testing.T) {
				var value map[string]any
				if err := json.Unmarshal(fixtures[kind], &value); err != nil {
					t.Fatal(err)
				}
				mutate(value)
				data, err := json.Marshal(value)
				if err != nil {
					t.Fatal(err)
				}
				var view oas.TransactionView
				if err := json.Unmarshal(data, &view); err == nil && view.Validate() == nil {
					t.Fatalf("accepted incomplete or invalid technical facts: %s", data)
				}
			})
		}
	}
}

func TestContractCallViewsPreserveOpaquePayloadAndPayment(t *testing.T) {
	for _, raw := range []string{
		`{"family":"evm","action":{"kind":"contract_call","chain_id":"1","payment":{"mode":"self","nonce":"0","gas_limit":"50000","max_fee_per_gas":"1","max_priority_fee_per_gas":"1"},"event":{"to":"0x1111111111111111111111111111111111111111","value":"0","data":"0x"},"built":{"type":2,"nonce":"0","to":"0x1111111111111111111111111111111111111111","value":"0","calldata":"0x","gas_limit":"50000","max_fee_per_gas":"1","max_priority_fee_per_gas":"1","authorization_list":[]}}}`,
		`{"family":"evm","action":{"kind":"contract_call","chain_id":"1","payment":{"mode":"sponsored","sponsor":"0x2222222222222222222222222222222222222222","delegate_nonce":"0","authorization":null},"event":{"to":"0x1111111111111111111111111111111111111111","value":"7","data":"0xdeadbeef"},"built":null}}`,
	} {
		var view oas.TransactionView
		if err := json.Unmarshal([]byte(raw), &view); err != nil {
			t.Fatal(err)
		}
		if err := view.Validate(); err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(&view)
		if err != nil {
			t.Fatal(err)
		}
		requireNoDuplicateKeys(t, data)
		if !reflect.DeepEqual(genericJSON(t, []byte(raw)), genericJSON(t, data)) {
			t.Fatalf("opaque signing facts changed: %s", data)
		}
		var value map[string]any
		if err := json.Unmarshal([]byte(raw), &value); err != nil {
			t.Fatal(err)
		}
		for _, field := range []string{"to", "value", "data"} {
			event := value["action"].(map[string]any)["event"].(map[string]any)
			saved := event[field]
			delete(event, field)
			data, err := json.Marshal(value)
			if err != nil {
				t.Fatal(err)
			}
			var invalid oas.TransactionView
			if err := json.Unmarshal(data, &invalid); err == nil && invalid.Validate() == nil {
				t.Fatalf("accepted contract call missing %s", field)
			}
			event[field] = saved
		}
	}
}

func TestTransactionContextRoundTripsNestedResults(t *testing.T) {
	for _, result := range []string{
		`{"status":"available","amount":"841373","script_pubkey":"","best_block_hash":"0000000000000000000214582b90fa94e82b30ef46c70f64aba798747bbfcad8"}`,
		`{"status":"not_found"}`,
		`{"status":"unavailable","reason":"not_configured"}`,
		`{"status":"unavailable","reason":"timeout"}`,
		`{"status":"unavailable","reason":"unreachable"}`,
		`{"status":"unavailable","reason":"wrong_network"}`,
		`{"status":"unavailable","reason":"invalid_response"}`,
		`{"status":"unavailable","reason":"rpc_error"}`,
	} {
		raw := `{"intent_hash":"sha256:` + strings.Repeat("a", 64) + `","items":[{"kind":"bitcoin_prevout","input_index":0,"source_id":null,"observed_at":"2026-11-15T12:00:00Z","result":` + result + `}]}`
		var context oas.TransactionContext
		if err := json.Unmarshal([]byte(raw), &context); err != nil {
			t.Fatal(err)
		}
		if err := context.Validate(); err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(&context)
		if err != nil {
			t.Fatal(err)
		}
		requireNoDuplicateKeys(t, data)
		if !reflect.DeepEqual(genericJSON(t, []byte(raw)), genericJSON(t, data)) {
			t.Fatalf("context provenance or result changed: %s", data)
		}
	}
}

func TestTransactionContextRejectsMalformedResults(t *testing.T) {
	for _, result := range []string{
		`{"status":"future"}`,
		`{"status":"available","script_pubkey":"","best_block_hash":"0000000000000000000214582b90fa94e82b30ef46c70f64aba798747bbfcad8"}`,
		`{"status":"available","amount":"0","best_block_hash":"0000000000000000000214582b90fa94e82b30ef46c70f64aba798747bbfcad8"}`,
		`{"status":"available","amount":"0","script_pubkey":""}`,
		`{"status":"unavailable"}`,
		`{"status":"unavailable","reason":"https://secret.invalid/token"}`,
	} {
		raw := `{"intent_hash":"sha256:` + strings.Repeat("a", 64) + `","items":[{"kind":"bitcoin_prevout","input_index":0,"source_id":null,"observed_at":"2026-11-15T12:00:00Z","result":` + result + `}]}`
		var context oas.TransactionContext
		if err := json.Unmarshal([]byte(raw), &context); err == nil && context.Validate() == nil {
			t.Fatalf("accepted malformed context result: %s", raw)
		}
	}
}

func TestRPCSourceRequestRejectsMissingOrUnknownFields(t *testing.T) {
	for _, raw := range []string{
		`{"endpoint":"https://user:password@rpc.example.invalid/path?token=secret"}`,
		`{"endpoint":"http://localhost:8332","headers":{"Authorization":"Bearer secret"}}`,
		`{"endpoint":"https://rpc.example.invalid","headers":{}}`,
	} {
		var request oas.ReplaceRPCSourceRequest
		if err := json.Unmarshal([]byte(raw), &request); err != nil {
			t.Fatal(err)
		}
	}
	for _, raw := range []string{
		`{}`,
		`{"endpoint":"https://rpc.example.invalid","enabled":true}`,
		`{"endpoint":"https://rpc.example.invalid","headers":{"Authorization":12}}`,
	} {
		var request oas.ReplaceRPCSourceRequest
		if err := json.Unmarshal([]byte(raw), &request); err == nil {
			t.Fatal("accepted invalid source replacement")
		}
	}
}
