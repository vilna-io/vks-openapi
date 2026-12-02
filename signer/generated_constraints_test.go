package signer

import (
	"context"
	"github.com/go-faster/jx"
	"github.com/ogen-go/ogen/ogenerrors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/vilna-io/vks-openapi/signer/oas"
)

func TestGeneratedPendingPairingRequiresChallenge(t *testing.T) {
	pending := &oas.PendingHubPairing{
		State:               oas.PendingHubPairingStatePendingConfirmation,
		HubID:               uuid.MustParse("019d0000-0000-7000-8000-0000000000e1"),
		IdentityPublicKey:   []byte("verified-hub-identity-public-key"),
		IdentityFingerprint: oas.Fingerprint("sha256:" + strings.Repeat("a", 64)),
		Challenge:           oas.EnrollmentChallenge("stable-enrollment-challenge"),
		Endpoint:            url.URL{Scheme: "https", Host: "hub.example"},
		ExpiresAt:           time.Unix(1_800_000_000, 0).UTC(),
	}
	if err := pending.Validate(); err != nil {
		t.Fatalf("valid pending pairing failed generated validation: %v", err)
	}

	pending.Challenge = nil
	if err := pending.Validate(); err == nil {
		t.Fatal("generated pending pairing validation accepted an absent challenge")
	}
}

func TestGeneratedTransactionHashIsNonEmptyAndChainSpecific(t *testing.T) {
	evmHash := oas.TransactionHash("0x" + strings.Repeat("ab", 32))
	if err := evmHash.Validate(); err != nil {
		t.Fatalf("generated TransactionHash rejected a valid EVM transaction hash: %v", err)
	}
	if err := oas.TransactionHash("").Validate(); err == nil {
		t.Fatal("generated TransactionHash accepted an empty value")
	}
}

func TestGeneratedSettingsMaxAccountsBoundsAreEnforced(t *testing.T) {
	now := time.Unix(1_800_000_000, 0).UTC()
	for _, maxAccounts := range []int64{1, 2, 100000} {
		settings := &oas.Settings{Name: oas.NewOptString("owner"), MaxAccounts: maxAccounts, UpdatedAt: now}
		if err := settings.Validate(); err != nil {
			t.Errorf("generated Settings rejected max_accounts %d: %v", maxAccounts, err)
		}
	}
	for _, maxAccounts := range []int64{0, -1, 100001} {
		settings := &oas.Settings{Name: oas.NewOptString("owner"), MaxAccounts: maxAccounts, UpdatedAt: now}
		if err := settings.Validate(); err == nil {
			t.Errorf("generated Settings accepted max_accounts %d", maxAccounts)
		}
	}
}

// The response's name is optional: PUT {"max_accounts":5} before any name exists
// is contract-valid and must leave a representable 200 body.
func TestGeneratedSettingsNameIsOptionalUntilSet(t *testing.T) {
	now := time.Unix(1_800_000_000, 0).UTC()
	nameless := &oas.Settings{MaxAccounts: 5, UpdatedAt: now}
	if err := nameless.Validate(); err != nil {
		t.Fatalf("generated Settings rejected an absent name: %v", err)
	}
	empty := &oas.Settings{Name: oas.NewOptString(""), MaxAccounts: 5, UpdatedAt: now}
	if err := empty.Validate(); err == nil {
		t.Fatal("generated Settings accepted an empty name (minLength 1 when present)")
	}
}

func TestGeneratedAuditConstraints(t *testing.T) {
	canonical := "sha256:" + strings.Repeat("b", 64)
	for _, value := range []oas.AuditEventPayloadHash{"", oas.AuditEventPayloadHash(canonical)} {
		if err := value.Validate(); err != nil {
			t.Errorf("generated AuditEventPayloadHash rejected %q: %v", value, err)
		}
	}
	if err := oas.AuditEventPayloadHash("SHA256:" + strings.Repeat("b", 64)).Validate(); err == nil {
		t.Fatal("generated AuditEventPayloadHash accepted a non-canonical hash")
	}

	event := &oas.AuditEvent{
		Actor:            oas.NewHistoricalUnknownAuditActorAuditActor(oas.HistoricalUnknownAuditActor{Kind: oas.HistoricalUnknownAuditActorKindHistoricalUnknown}),
		AuditEventID:     uuid.MustParse("019d0000-0000-7000-8000-000000000001"),
		SignerID:         uuid.MustParse("019d0000-0000-7000-8000-000000000002"),
		Sequence:         0,
		EventType:        "SIGNER_INITIALIZED",
		EventPayloadHash: "",
		CanonicalHash:    oas.Hash(canonical),
		CreatedAt:        time.Unix(1_700_000_000, 0).UTC(),
	}
	if err := event.Validate(); err != nil {
		t.Fatalf("generated AuditEvent rejected sequence zero: %v", err)
	}
	event.Sequence = -1
	if err := event.Validate(); err == nil {
		t.Fatal("generated AuditEvent accepted a negative sequence")
	}

	// Optional vault and account bindings validate both when absent and present.
	event.Sequence = 0
	event.VaultID = oas.NewOptUUID(uuid.MustParse("019d0000-0000-7000-8000-000000000003"))
	event.AccountID = oas.NewOptUUID(uuid.MustParse("019d0000-0000-7000-8000-000000000004"))
	if err := event.Validate(); err != nil {
		t.Fatalf("generated AuditEvent rejected optional vault/account bindings: %v", err)
	}
}

func TestAuditActorVariantsAndPrivacy(t *testing.T) {
	for _, tc := range []struct {
		wire    string
		variant oas.AuditActorType
	}{
		{`{"kind":"human","user_id":"019d0000-0000-7000-8000-000000000001","login_snapshot":"Alice"}`, oas.HumanAuditActorAuditActor},
		{`{"kind":"system","future":true}`, oas.SystemAuditActorAuditActor},
		{`{"kind":"historical_unknown"}`, oas.HistoricalUnknownAuditActorAuditActor},
	} {
		var actor oas.AuditActor
		if err := actor.Decode(jx.DecodeStr(tc.wire)); err != nil {
			t.Fatal(err)
		}
		if actor.Type != tc.variant {
			t.Fatalf("actor variant = %q, want %q", actor.Type, tc.variant)
		}
		if tc.variant == oas.HumanAuditActorAuditActor {
			human, ok := actor.GetHumanAuditActor()
			if !ok || human.UserID != uuid.MustParse("019d0000-0000-7000-8000-000000000001") || human.LoginSnapshot != "Alice" {
				t.Fatalf("human actor changed: %+v", human)
			}
		}
		var e jx.Encoder
		actor.Encode(&e)
		if strings.Count(string(e.Bytes()), `"kind"`) != 1 {
			t.Fatal("actor discriminator duplication")
		}
		var roundtrip oas.AuditActor
		if err := roundtrip.Decode(jx.DecodeBytes(e.Bytes())); err != nil || roundtrip != actor {
			t.Fatalf("actor roundtrip changed: %+v, err %v", roundtrip, err)
		}
	}
	for _, wire := range []string{`{}`, `{"kind":"unknown"}`, `{"kind":"human"}`} {
		var actor oas.AuditActor
		if err := actor.Decode(jx.DecodeStr(wire)); err == nil {
			t.Errorf("accepted actor %s", wire)
		}
	}
}

func TestGeneratedAuthWireConstraints(t *testing.T) {
	for _, tc := range []struct {
		value string
		valid bool
	}{{"a", true}, {strings.Repeat("a", 64), true}, {"", false}, {strings.Repeat("a", 65), false}, {".a", false}, {" a", false}, {"é", false}} {
		if err := oas.Login(tc.value).Validate(); (err == nil) != tc.valid {
			t.Errorf("login %q: %v", tc.value, err)
		}
	}
	for _, n := range []int{7, 8, 1024, 1025} {
		value := strings.Repeat("界", n)
		if err := oas.NewPassword(value).Validate(); (err == nil) != (n >= 8 && n <= 1024) {
			t.Errorf("password length %d: %v", n, err)
		}
	}
	if err := oas.Password("old").Validate(); err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"000001", "00001", "0000001", "１２３４５６"} {
		if err := oas.TOTPCode(code).Validate(); (err == nil) != (code == "000001") {
			t.Errorf("code %q: %v", code, err)
		}
	}
	for _, tc := range []struct {
		wire  string
		valid bool
	}{
		{`{"kind":"password","password":"old"}`, true}, {`{"kind":"totp","code":"000001"}`, true},
		{`{}`, false}, {`{"kind":"unknown"}`, false}, {`{"kind":"password"}`, false},
		{`{"kind":"password","password":"old","code":"000001"}`, false},
		{`{"kind":"totp","code":"000001","password":"old"}`, false},
	} {
		var value oas.Confirmation
		err := value.Decode(jx.DecodeStr(tc.wire))
		if (err == nil) != tc.valid {
			t.Errorf("confirmation %s: %v", tc.wire, err)
		}
		if err == nil {
			var e jx.Encoder
			value.Encode(&e)
			if strings.Count(string(e.Bytes()), `"kind"`) != 1 {
				t.Fatal("confirmation tag duplication")
			}
		}
	}
	for _, tc := range []struct {
		wire  string
		valid bool
	}{
		{`{"state":"activation_required","totp_policy":"optional","can_change_login":true,"activation_expires_at":"2026-10-25T00:00:00Z"}`, true},
		{`{"state":"totp_required","future":true}`, true},
		{`{"state":"totp_setup_required","totp_policy":"optional"}`, true},
		{`{"state":"authenticated","totp_policy":"optional","totp_enabled":false,"can_change_login":true}`, true},
		{`{}`, false}, {`{"state":"unknown"}`, false}, {`{"state":"authenticated"}`, false},
	} {
		var value oas.SessionFlow
		err := value.Decode(jx.DecodeStr(tc.wire))
		if (err == nil) != tc.valid {
			t.Errorf("flow %s: %v", tc.wire, err)
		}
		if err == nil {
			var e jx.Encoder
			value.Encode(&e)
			if strings.Count(string(e.Bytes()), `"state"`) != 1 {
				t.Fatal("flow tag duplication")
			}
		}
	}
	var req oas.CreateSessionRequest
	wire := `{"login":"alice","password":"界界界界界界界界"}`
	if err := req.Decode(jx.DecodeStr(wire)); err != nil || string(req.Password) != strings.Repeat("界", 8) {
		t.Fatalf("Unicode password changed: %v", err)
	}
	for _, field := range []string{`"role":"owner"`, `"user_id":"019d0000-0000-7000-8000-000000000001"`} {
		if err := req.Decode(jx.DecodeStr(`{"login":"alice","password":"old",` + field + `}`)); err == nil {
			t.Fatalf("accepted injected %s", field)
		}
	}
}

type authBoundary struct {
	oas.UnimplementedHandler
	calls     int
	operation oas.OperationName
}

func (h *authBoundary) HandleAuth(ctx context.Context, operation oas.OperationName, auth oas.Auth) (context.Context, error) {
	h.calls++
	h.operation = operation
	return ctx, nil
}
func (h *authBoundary) NewError(ctx context.Context, err error) *oas.ProblemStatusCode {
	return &oas.ProblemStatusCode{StatusCode: ogenerrors.ErrorCode(err)}
}

func TestGeneratedBearerBoundary(t *testing.T) {
	h := &authBoundary{}
	server, err := oas.NewServer(h, h)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, path, body, bearer, activity string
		calls                                int
		status                               int
	}{
		{"GET", "/status", "", "", "", 0, 401},
		{"GET", "/status", "", "Bearer opaque", "", 1, 501},
		{"GET", "/status", "", "Bearer opaque", "invalid", 1, 400},
		{"POST", "/sessions", `{"login":"alice","password":"old"}`, "", "", 0, 501},
	} {
		before := h.calls
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		if tc.bearer != "" {
			req.Header.Set("Authorization", tc.bearer)
		}
		if tc.activity != "" {
			req.Header.Set("X-Signer-Activity", tc.activity)
		}
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)
		if rec.Code != tc.status || h.calls-before != tc.calls {
			t.Errorf("%s %s: status %d calls %d body %s", tc.method, tc.path, rec.Code, h.calls-before, rec.Body.String())
		}
		if tc.calls > 0 && h.operation != oas.GetStatusOperation {
			t.Errorf("operation = %s", h.operation)
		}
	}
}

// Dropping a supported state breaks decoding stored transaction responses.
func TestGeneratedTransactionStateRoundTripsSupportedValues(t *testing.T) {
	for _, value := range []string{
		"pending_decision", "approved", "rejected", "signing",
		"participation_completed", "signed", "failed", "expired",
	} {
		t.Run(value, func(t *testing.T) {
			wire := `"` + value + `"`
			var state oas.TransactionState
			if err := state.Decode(jx.DecodeStr(wire)); err != nil {
				t.Fatalf("decode supported state: %v", err)
			}
			if string(state) != value {
				t.Fatalf("decoded state = %q, want %q", state, value)
			}
			if err := state.Validate(); err != nil {
				t.Fatalf("validate supported state: %v", err)
			}
			var encoded jx.Encoder
			state.Encode(&encoded)
			if string(encoded.Bytes()) != wire {
				t.Fatalf("encoded state = %s, want %s", encoded.Bytes(), wire)
			}
		})
	}
	for _, wire := range []string{`"unknown"`, `""`} {
		var state oas.TransactionState
		if err := state.Decode(jx.DecodeStr(wire)); err != nil {
			t.Fatalf("decode unknown state for validation: %v", err)
		}
		if err := state.Validate(); err == nil {
			t.Errorf("validated unknown state %s", wire)
		}
	}
}

type stateFilterBoundary struct {
	authBoundary
	transaction oas.ListTransactionsParams
	vault       oas.ListVaultsParams
}

func (h *stateFilterBoundary) ListTransactions(_ context.Context, p oas.ListTransactionsParams) (oas.ListTransactionsRes, error) {
	h.transaction = p
	return &oas.ListTransactionsResponse{Items: []oas.Transaction{}, Pager: oas.Pager{Limit: 30, Page: 1, TotalPages: 1}}, nil
}
func (h *stateFilterBoundary) ListVaults(_ context.Context, p oas.ListVaultsParams) (oas.ListVaultsRes, error) {
	h.vault = p
	return &oas.ListVaultsResponse{Items: []oas.Vault{}, Pager: oas.Pager{Limit: 30, Page: 1, TotalPages: 1}}, nil
}
func (h *stateFilterBoundary) Auth(context.Context, oas.OperationName) (oas.Auth, error) {
	return oas.Auth{Token: "opaque"}, nil
}

func TestGeneratedCollectionStateFilters(t *testing.T) {
	h := &stateFilterBoundary{}
	server, err := oas.NewServer(h, h)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path, state string
		max         int
	}{{"/transactions", "participation_completed", 8}, {"/vaults", "invited", 4}} {
		for _, q := range []struct {
			query  string
			status int
		}{
			{"", 200}, {"state=" + tc.state, 200}, {strings.TrimSuffix(strings.Repeat("state="+tc.state+"&", tc.max), "&"), 200},
			{strings.TrimSuffix(strings.Repeat("state="+tc.state+"&", tc.max+1), "&"), 400},
			{"state=", 400}, {"state=unknown", 400}, {"state=" + tc.state + "&state=unknown", 400},
		} {
			req := httptest.NewRequest("GET", tc.path+"?"+q.query, nil)
			req.Header.Set("Authorization", "Bearer opaque")
			rec := httptest.NewRecorder()
			server.ServeHTTP(rec, req)
			if rec.Code != q.status {
				t.Fatalf("%s?%s: status %d body %s", tc.path, q.query, rec.Code, rec.Body.String())
			}
			if q.status == 200 && (!strings.Contains(rec.Body.String(), `"items":[]`) || !strings.Contains(rec.Body.String(), `"total_pages":1`)) {
				t.Fatalf("collection envelope changed: %s", rec.Body.String())
			}
		}
	}
	// Exercise the real generated client encoder and server decoder together.
	var encodedStates []string
	transport := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		encodedStates = r.URL.Query()["state"]
		server.ServeHTTP(w, r)
	}))
	defer transport.Close()
	client, err := oas.NewClient(transport.URL, h)
	if err != nil {
		t.Fatal(err)
	}
	transactions := []oas.TransactionState{oas.TransactionStatePendingDecision, oas.TransactionStateParticipationCompleted, oas.TransactionStatePendingDecision}
	if _, err := client.ListTransactions(context.Background(), oas.ListTransactionsParams{State: transactions}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(encodedStates, []string{"pending_decision", "participation_completed", "pending_decision"}) {
		t.Fatalf("client must repeat singular state query keys: %#v", encodedStates)
	}
	if !reflect.DeepEqual(h.transaction.State, transactions) || h.transaction.Limit.Value != 30 || h.transaction.Page.Value != 1 {
		t.Fatalf("transaction query changed: %+v", h.transaction)
	}
	vaults := []oas.VaultState{oas.VaultStateInvited, oas.VaultStateAccepted}
	if _, err := client.ListVaults(context.Background(), oas.ListVaultsParams{State: vaults}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(h.vault.State, vaults) {
		t.Fatalf("vault query changed: %+v", h.vault)
	}
	for _, states := range [][]oas.TransactionState{nil, {}} {
		if _, err := client.ListTransactions(context.Background(), oas.ListTransactionsParams{State: states}); err != nil {
			t.Fatal(err)
		}
		if len(h.transaction.State) != 0 {
			t.Fatalf("empty filter changed: %+v", h.transaction)
		}
	}
}
