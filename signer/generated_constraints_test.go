package signer

import (
	"context"
	"encoding/json"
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
	for _, maxAccounts := range []int64{1, 2, 1000000} {
		settings := &oas.Settings{Name: oas.NewOptString("owner"), MaxAccounts: maxAccounts, UpdatedAt: now}
		if err := settings.Validate(); err != nil {
			t.Errorf("generated Settings rejected max_accounts %d: %v", maxAccounts, err)
		}
	}
	for _, maxAccounts := range []int64{0, -1, 1000001} {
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
		Actor:            oas.NewSystemAuditActorAuditActor(oas.SystemAuditActor{Kind: oas.SystemAuditActorKindSystem}),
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
	for _, wire := range []string{`{}`, `{"kind":"unknown"}`, `{"kind":"human"}`, `{"kind":"historical_unknown"}`} {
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
	invitation  oas.ListInvitationsParams
}

func (h *stateFilterBoundary) ListInvitations(_ context.Context, p oas.ListInvitationsParams) (oas.ListInvitationsRes, error) {
	h.invitation = p
	return &oas.ListInvitationsResponse{Items: []oas.Invitation{}, Pager: oas.Pager{Limit: 30, Page: 1, TotalPages: 1}}, nil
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
	}{{"/transactions", "participation_completed", 8}, {"/vaults", "invited", 4}, {"/invitations", "withdrawn", 6}} {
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
	invitations := []oas.InvitationStatesItem{oas.InvitationStatesItemPending, oas.InvitationStatesItemFinal}
	if _, err := client.ListInvitations(context.Background(), oas.ListInvitationsParams{State: invitations}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(h.invitation.State, invitations) || !reflect.DeepEqual(encodedStates, []string{"pending", "final"}) {
		t.Fatalf("invitation query changed: %+v, encoded %#v", h.invitation, encodedStates)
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

const invitationFixture = `{
	"invitation_id": "019d0000-0000-7000-8000-0000000000a1",
	"kind": "replacement",
	"vault_id": "019d0000-0000-7000-8000-0000000000a2",
	"sequence": 1,
	"vault_hash": "sha256:` + "1111111111111111111111111111111111111111111111111111111111111111" + `",
	"previous_vault_hash": "sha256:` + "2222222222222222222222222222222222222222222222222222222222222222" + `",
	"state": "pending",
	"seats": [{
		"seat": "urn:vks:seat:019d0000-0000-7000-8000-0000000000a3",
		"required": true,
		"holder": {
			"signer_id": "019d0000-0000-7000-8000-0000000000a4",
			"seat": "urn:vks:seat:019d0000-0000-7000-8000-0000000000a3",
			"required": true,
			"identity_fingerprint": "sha256:` + "3333333333333333333333333333333333333333333333333333333333333333" + `",
			"encryption_fingerprint": "sha256:` + "4444444444444444444444444444444444444444444444444444444444444444" + `"
		}
	}],
	"removed_participants": ["019d0000-0000-7000-8000-0000000000a5"],
	"warnings": [{"kind": "keeps_removed_participant", "signer_id": "019d0000-0000-7000-8000-0000000000a6"}],
	"accounts_losing_signing_count": 0,
	"accounts_losing_signing": [],
	"accounts_at_risk_hash": "sha256:600e751dd64f1f3fb86ae9bd0d54e3a6a1762af31d15567898830b4adbe60b4b",
	"access_rule": {"required_signer_ids": ["019d0000-0000-7000-8000-0000000000a4"], "additional_signer_ids": [], "threshold_k": 0},
	"received_at": "2026-12-01T00:00:00Z",
	"expires_at": "2026-12-02T00:00:00Z"
}`

func decodeInvitation(t *testing.T, mutate func(map[string]any)) (*oas.Invitation, error) {
	t.Helper()
	var fields map[string]any
	if err := json.Unmarshal([]byte(invitationFixture), &fields); err != nil {
		t.Fatal(err)
	}
	mutate(fields)
	wire, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	var invitation oas.Invitation
	if err := invitation.Decode(jx.DecodeBytes(wire)); err != nil {
		return nil, err
	}
	return &invitation, invitation.Validate()
}

type acceptBoundary struct {
	authBoundary
	calls   int
	request oas.OptAcceptInvitationRequest
}

func (h *acceptBoundary) AcceptInvitation(_ context.Context, req oas.OptAcceptInvitationRequest, _ oas.AcceptInvitationParams) (oas.AcceptInvitationRes, error) {
	h.calls++
	h.request = req
	return &oas.NotFoundProblem{}, nil
}

// A first version's acceptance needs no body; a later version's carries the
// confirmations. Either way the body is a closed record.
func TestAcceptInvitationBodyIsOptionalAndClosed(t *testing.T) {
	h := &acceptBoundary{}
	server, err := oas.NewServer(h, h)
	if err != nil {
		t.Fatal(err)
	}
	hash := "sha256:" + strings.Repeat("c", 64)
	for _, tc := range []struct {
		name, body string
		set        bool
		called     bool
	}{
		{"no body", "", false, true},
		{"empty record", `{}`, true, true},
		{"every confirmation", `{"version_hash_confirmed":"` + hash + `","new_holders_confirmed":true,"removed_participants_confirmed":["019d0000-0000-7000-8000-0000000000a5"],"accounts_at_risk_hash":"` + hash + `"}`, true, true},
		{"unknown field", `{"version_hash_confirmed":"` + hash + `","future":true}`, false, false},
		{"malformed hash", `{"version_hash_confirmed":"sha256:ABC"}`, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := h.calls
			h.request = oas.OptAcceptInvitationRequest{}
			req := httptest.NewRequest("POST", "/invitations/019d0000-0000-7000-8000-0000000000a1/actions/accept", strings.NewReader(tc.body))
			if tc.body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			req.Header.Set("Authorization", "Bearer opaque")
			rec := httptest.NewRecorder()
			server.ServeHTTP(rec, req)
			called := h.calls-before == 1
			if called != tc.called {
				t.Fatalf("handler called = %v, want %v; status %d body %s", called, tc.called, rec.Code, rec.Body.String())
			}
			if !tc.called && rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body %s", rec.Code, rec.Body.String())
			}
			if tc.called && h.request.Set != tc.set {
				t.Fatalf("request set = %v, want %v", h.request.Set, tc.set)
			}
		})
	}
}

func TestInvitationCarriesTheAtRiskHash(t *testing.T) {
	if _, err := decodeInvitation(t, func(fields map[string]any) { delete(fields, "accounts_at_risk_hash") }); err == nil {
		t.Error("invitation without accounts_at_risk_hash accepted")
	}
	if _, err := decodeInvitation(t, func(fields map[string]any) { fields["accounts_at_risk_hash"] = "sha256:ABC" }); err == nil {
		t.Error("malformed accounts_at_risk_hash accepted")
	}
}

// Accepting a later version confirms the at-risk list by its hash; the list
// of ids it once carried is an unknown field.
func TestAcceptConfirmsByTheAtRiskHash(t *testing.T) {
	h := &acceptBoundary{}
	server, err := oas.NewServer(h, h)
	if err != nil {
		t.Fatal(err)
	}
	hash := "sha256:" + strings.Repeat("c", 64)
	for _, tc := range []struct {
		name, body string
		called     bool
	}{
		{"at-risk hash", `{"accounts_at_risk_hash":"` + hash + `"}`, true},
		{"id list", `{"accounts_at_risk_hash":"` + hash + `","accounts_losing_signing_confirmed":[]}`, false},
		{"malformed hash", `{"accounts_at_risk_hash":"sha256:ABC"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := h.calls
			h.request = oas.OptAcceptInvitationRequest{}
			req := httptest.NewRequest("POST", "/invitations/019d0000-0000-7000-8000-0000000000a1/actions/accept", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer opaque")
			rec := httptest.NewRecorder()
			server.ServeHTTP(rec, req)
			called := h.calls-before == 1
			if called != tc.called {
				t.Fatalf("handler called = %v, want %v; status %d body %s", called, tc.called, rec.Code, rec.Body.String())
			}
			if !tc.called && rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestInvitationKindStateAndDecisionAreOpenStrings(t *testing.T) {
	if _, err := decodeInvitation(t, func(map[string]any) {}); err != nil {
		t.Fatalf("valid invitation refused: %v", err)
	}
	invitation, err := decodeInvitation(t, func(fields map[string]any) {
		fields["kind"] = "future_kind"
		fields["state"] = "future_state"
		fields["decision"] = "future_decision"
		fields["warnings"] = []any{map[string]any{"kind": "future_warning", "signer_id": "019d0000-0000-7000-8000-0000000000a6"}}
	})
	if err != nil {
		t.Fatalf("unknown kind, state or warning kind refused: %v", err)
	}
	if invitation.Kind != "future_kind" || string(invitation.State) != "future_state" || invitation.Decision.Value != "future_decision" || invitation.Warnings[0].Kind != "future_warning" {
		t.Fatalf("open strings changed: %+v", invitation)
	}
}

// The vault lifecycle stays closed: later-version progress appears in new
// fields and in invitations, never as new vault states.
func TestVaultStateEnumIsUnchanged(t *testing.T) {
	for _, value := range []oas.VaultState{oas.VaultStateInvited, oas.VaultStateAccepted, oas.VaultStateRejected, oas.VaultStateExpired} {
		if err := value.Validate(); err != nil {
			t.Errorf("vault state %q refused: %v", value, err)
		}
	}
	for _, value := range []oas.VaultState{"joining", "joined", "replaced", ""} {
		if err := value.Validate(); err == nil {
			t.Errorf("vault state %q accepted", value)
		}
	}
	if got := oas.VaultStateExpired.AllValues(); len(got) != 4 {
		t.Fatalf("vault states = %v, want four", got)
	}
}

func TestSequenceIsBounded(t *testing.T) {
	for _, tc := range []struct {
		sequence int
		valid    bool
	}{{0, true}, {63, true}, {64, false}, {-1, false}} {
		_, err := decodeInvitation(t, func(fields map[string]any) { fields["sequence"] = tc.sequence })
		if (err == nil) != tc.valid {
			t.Errorf("invitation sequence %d: err %v", tc.sequence, err)
		}
	}
	// The generated client refuses an out-of-range sequence in a response.
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"item":` + strings.Replace(invitationFixture, `"sequence": 1`, `"sequence": 64`, 1) + `}`))
	}))
	defer backend.Close()
	client, err := oas.NewClient(backend.URL, &stateFilterBoundary{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.GetInvitation(context.Background(), oas.GetInvitationParams{InvitationID: uuid.New()}); err == nil {
		t.Fatal("client decoded an invitation with sequence 64")
	}
	offer := oas.RemovalOffer{
		VaultHash:         oas.Hash("sha256:" + strings.Repeat("d", 64)),
		PreviousVaultHash: oas.Hash("sha256:" + strings.Repeat("e", 64)),
		Sequence:          0,
		ReceivedAt:        time.Unix(1_800_000_000, 0).UTC(),
		Seats:             []oas.InvitationSeat{},
	}
	if err := offer.Validate(); err == nil {
		t.Fatal("removal offer accepted sequence 0: a removal is always a later version")
	}
	offer.Sequence = 63
	if err := offer.Validate(); err != nil {
		t.Fatalf("removal offer refused sequence 63: %v", err)
	}
}

func TestInvitationListsAreBounded(t *testing.T) {
	participants := func(n int) []any {
		ids := make([]any, n)
		for i := range ids {
			ids[i] = uuid.NewString()
		}
		return ids
	}
	for _, tc := range []struct {
		name   string
		mutate func(map[string]any)
		valid  bool
	}{
		{"five removed participants", func(fields map[string]any) { fields["removed_participants"] = participants(5) }, true},
		{"six removed participants", func(fields map[string]any) { fields["removed_participants"] = participants(6) }, false},
		{"a million accounts losing signing", func(fields map[string]any) { fields["accounts_losing_signing_count"] = 1000000 }, true},
		{"over a million accounts losing signing", func(fields map[string]any) { fields["accounts_losing_signing_count"] = 1000001 }, false},
	} {
		if _, err := decodeInvitation(t, tc.mutate); (err == nil) != tc.valid {
			t.Errorf("%s: err %v", tc.name, err)
		}
	}
}

func TestCeremonyCodesWithoutProducerAreNotListed(t *testing.T) {
	for _, code := range []string{"ceremony.stale_attempt", "ceremony.native_state_lost", "ceremony.public_key_mismatch"} {
		if slicesContain(oas.ProblemCodes, code) {
			t.Errorf("problem code %s is listed", code)
		}
	}
}

func TestEveryNewProblemCodeIsListed(t *testing.T) {
	for _, code := range []string{
		"invitation.not_found", "invitation.not_pending", "invitation.expired",
		"invitation.withdrawn", "invitation.sibling_live", "invitation.marks_missing",
		"invitation.accounts_unconfirmed", "invitation.revocation_not_allowed",
		"vault.removal_not_allowed",
	} {
		if !slicesContain(oas.ProblemCodes, code) {
			t.Errorf("problem code %s is not listed", code)
		}
	}
}

func TestVaultParticipantsAreBounded(t *testing.T) {
	for _, tc := range []struct {
		count int
		valid bool
	}{{5, true}, {6, false}} {
		var fields map[string]any
		if err := json.Unmarshal([]byte(vaultFixture), &fields); err != nil {
			t.Fatal(err)
		}
		participant := fields["participants"].([]any)[0]
		participants := make([]any, tc.count)
		for i := range participants {
			participants[i] = participant
		}
		fields["participants"] = participants
		wire, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		var vault oas.Vault
		if err := vault.Decode(jx.DecodeBytes(wire)); err != nil {
			t.Fatal(err)
		}
		if err := vault.Validate(); (err == nil) != tc.valid {
			t.Errorf("vault with %d participants: err %v", tc.count, err)
		}
	}
}
