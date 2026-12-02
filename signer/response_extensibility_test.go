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
