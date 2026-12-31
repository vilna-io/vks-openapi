package signer

import (
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

var expectedResourceRefs = map[string]string{
	"/sessions":                             "./resources/sessions/index.yaml",
	"/sessions/current":                     "./resources/sessions/current/index.yaml",
	"/sessions/current/actions/verify-totp": "./resources/sessions/current/actions/verify-totp.yaml",
	"/sessions/current/actions/activate":    "./resources/sessions/current/actions/activate.yaml",
	"/me/totp/setup":                        "./resources/me/totp/setup/index.yaml",
	"/me/totp/setup/actions/confirm":        "./resources/me/totp/setup/actions/confirm.yaml",
	"/me/totp/actions/disable":              "./resources/me/totp/actions/disable.yaml",
	"/me/actions/change-password":           "./resources/me/actions/change-password.yaml",
	"/users":                                "./resources/users/index.yaml",
	"/users/{user_id}":                      "./resources/users/by_id/index.yaml",
	"/users/{user_id}/actions/reset-access": "./resources/users/by_id/actions/reset-access.yaml",
	"/users/{user_id}/actions/delete":       "./resources/users/by_id/actions/delete.yaml",
	"/auth-settings":                        "./resources/auth-settings/index.yaml",

	"/status":                                     "./resources/status.yaml",
	"/hub-support":                                "./resources/hub-support.yaml",
	"/settings":                                   "./resources/settings.yaml",
	"/settings/rpc-sources":                       "./resources/settings_rpc_sources.yaml",
	"/settings/rpc-sources/{chain_gid}":           "./resources/settings_rpc_sources_chain_gid.yaml",
	"/hub-pairing":                                "./resources/hub-pairing/index.yaml",
	"/hub-pairing/actions/begin":                  "./resources/hub-pairing/actions/begin.yaml",
	"/hub-pairing/actions/confirm":                "./resources/hub-pairing/actions/confirm.yaml",
	"/hub-pairing/actions/cancel":                 "./resources/hub-pairing/actions/cancel.yaml",
	"/invitations":                                "./resources/invitations.yaml",
	"/invitations/{invitation_id}":                "./resources/invitations_invitation_id.yaml",
	"/invitations/{invitation_id}/actions/accept": "./resources/invitations_invitation_id_actions_accept.yaml",
	"/invitations/{invitation_id}/actions/reject": "./resources/invitations_invitation_id_actions_reject.yaml",
	"/invitations/{invitation_id}/actions/revoke": "./resources/invitations_invitation_id_actions_revoke.yaml",
	"/vaults":            "./resources/vaults.yaml",
	"/vaults/{vault_id}": "./resources/vaults_vault_id.yaml",
	"/vaults/{vault_id}/actions/confirm-removal": "./resources/vaults_vault_id_actions_confirm_removal.yaml",
	"/accounts":                                      "./resources/accounts.yaml",
	"/accounts/{account_id}":                         "./resources/accounts_account_id.yaml",
	"/transactions":                                  "./resources/transactions.yaml",
	"/transactions/{transaction_id}":                 "./resources/transactions_transaction_id.yaml",
	"/transactions/{transaction_id}/context":         "./resources/transactions_transaction_id_context.yaml",
	"/transactions/{transaction_id}/actions/approve": "./resources/transactions_transaction_id_actions_approve.yaml",
	"/transactions/{transaction_id}/actions/reject":  "./resources/transactions_transaction_id_actions_reject.yaml",
	"/audit-events":                                  "./resources/audit-events/index.yaml",
}

var expectedOperationIDs = map[string]string{
	"POST /sessions":                             "createSession",
	"GET /sessions/current":                      "getCurrentSession",
	"DELETE /sessions/current":                   "deleteCurrentSession",
	"POST /sessions/current/actions/verify-totp": "verifyCurrentSessionTOTP",
	"POST /sessions/current/actions/activate":    "activateCurrentSession",
	"POST /me/totp/setup":                        "createMeTOTPSetup",
	"POST /me/totp/setup/actions/confirm":        "confirmMeTOTPSetup",
	"POST /me/totp/actions/disable":              "disableMeTOTP",
	"POST /me/actions/change-password":           "changeMePassword",
	"GET /users":                                 "listUsers",
	"GET /users/{user_id}":                       "getUser",
	"POST /users":                                "createUser",
	"POST /users/{user_id}/actions/reset-access": "resetUserAccess",
	"POST /users/{user_id}/actions/delete":       "deleteUser",
	"GET /auth-settings":                         "getAuthSettings",
	"PUT /auth-settings":                         "updateAuthSettings",

	"GET /status":                                         "getStatus",
	"GET /hub-support":                                    "getHubSupport",
	"GET /settings":                                       "getSettings",
	"PUT /settings":                                       "updateSettings",
	"GET /settings/rpc-sources":                           "listRPCSources",
	"PUT /settings/rpc-sources/{chain_gid}":               "replaceRPCSource",
	"DELETE /settings/rpc-sources/{chain_gid}":            "deleteRPCSource",
	"GET /hub-pairing":                                    "getHubPairing",
	"POST /hub-pairing/actions/begin":                     "beginHubPairing",
	"POST /hub-pairing/actions/confirm":                   "confirmHubPairing",
	"POST /hub-pairing/actions/cancel":                    "cancelHubPairing",
	"GET /invitations":                                    "listInvitations",
	"GET /invitations/{invitation_id}":                    "getInvitation",
	"POST /invitations/{invitation_id}/actions/accept":    "acceptInvitation",
	"POST /invitations/{invitation_id}/actions/reject":    "rejectInvitation",
	"POST /invitations/{invitation_id}/actions/revoke":    "revokeInvitation",
	"GET /vaults":                                         "listVaults",
	"GET /vaults/{vault_id}":                              "getVault",
	"POST /vaults/{vault_id}/actions/confirm-removal":     "confirmVaultRemoval",
	"GET /accounts":                                       "listAccounts",
	"GET /accounts/{account_id}":                          "getAccount",
	"GET /transactions":                                   "listTransactions",
	"GET /transactions/{transaction_id}":                  "getTransaction",
	"GET /transactions/{transaction_id}/context":          "getTransactionContext",
	"POST /transactions/{transaction_id}/actions/approve": "approveTransaction",
	"POST /transactions/{transaction_id}/actions/reject":  "rejectTransaction",
	"GET /audit-events":                                   "listAuditEvents",
}

var expectedListPaginationRefs = map[string][]string{
	"GET /invitations": {
		"../parameters/query/limit.yaml#/components/parameters/limit",
		"../parameters/query/page.yaml#/components/parameters/page",
		"../parameters/query/sort.yaml#/components/parameters/invitationSort",
		"../parameters/query/invitations_filter.yaml#/components/parameters/invitationStates",
	},
	"GET /vaults": {
		"../parameters/query/limit.yaml#/components/parameters/limit",
		"../parameters/query/page.yaml#/components/parameters/page",
		"../parameters/query/sort.yaml#/components/parameters/vaultSort",
		"../parameters/query/vaults_filter.yaml#/components/parameters/vaultStates",
	},
	"GET /accounts": {
		"../parameters/query/limit.yaml#/components/parameters/limit",
		"../parameters/query/page.yaml#/components/parameters/page",
		"../parameters/query/sort.yaml#/components/parameters/accountSort",
	},
	"GET /transactions": {
		"../parameters/query/limit.yaml#/components/parameters/limit",
		"../parameters/query/page.yaml#/components/parameters/page",
		"../parameters/query/sort.yaml#/components/parameters/transactionSort",
		"../parameters/query/transactions_filter.yaml#/components/parameters/transactionStates",
	},
	"GET /audit-events": {
		"../../parameters/query/limit.yaml#/components/parameters/limit",
		"../../parameters/query/page.yaml#/components/parameters/page",
		"../../parameters/query/sort.yaml#/components/parameters/auditEventSort",
	},
}

func TestVersionGateAcceptsFirstPublicationAgainstAnExistingBase(t *testing.T) {
	workspace, task := copyRootTask(t)
	initializeRepository(t, workspace)
	if err := os.WriteFile(filepath.Join(workspace, "README.md"), []byte("baseline\n"), 0o600); err != nil {
		t.Fatalf("write baseline fixture: %v", err)
	}
	runGit(t, workspace, "add", "README.md")
	runGit(t, workspace, "-c", "user.name=Contract Test", "-c", "user.email=contract-test@example.invalid", "commit", "-qm", "baseline")
	runGit(t, workspace, "switch", "-qc", "candidate")
	// No published surface at the base, but the product carries a version in
	// the working tree: without the version the gate would skip the product
	// instead of reporting the first-publication candidate.
	writeFile(t, filepath.Join(workspace, "signer", "contract", "VERSION"), "1.0.0\n")

	output, err := runFileTaskWithArgs(task, workspace, []string{"signer", "main"}, nil)
	if err != nil {
		t.Fatalf("run first-publication version gate: %v\n%s", err, output)
	}
	if !strings.Contains(output, "no published signer surface at main") {
		t.Fatalf("version gate did not report first-publication candidate mode:\n%s", output)
	}
}

func TestVersionGateSkipsAProductWithoutAContractVersion(t *testing.T) {
	workspace, task := copyRootTask(t)
	initializeRepository(t, workspace)
	if err := os.MkdirAll(filepath.Join(workspace, "signer"), 0o750); err != nil {
		t.Fatalf("create the product directory: %v", err)
	}

	output, err := runFileTaskWithArgs(task, workspace, []string{"signer"}, nil)
	if err != nil {
		t.Fatalf("version gate failed on a product without contract/VERSION: %v\n%s", err, output)
	}
	if !strings.Contains(output, "signer has no contract/VERSION yet — skipping") {
		t.Fatalf("version gate did not skip the unversioned product:\n%s", output)
	}
}

func TestVersionGateFailsClosedWhenGitDiscoveryFails(t *testing.T) {
	workspace, task := copyRootTask(t)
	writeFile(t, filepath.Join(workspace, "signer", "contract", "VERSION"), "1.0.0\n")
	fakeBin := filepath.Join(workspace, "bin")
	writeExecutable(t, filepath.Join(fakeBin, "git"), "#!/bin/sh\nexit 73\n")

	output, err := runFileTaskWithArgs(task, workspace, []string{"signer", "main"}, []string{
		"PATH=" + fakeBin + string(os.PathListSeparator) + os.Getenv("PATH"),
	})
	if err == nil {
		t.Fatalf("version gate accepted failed Git discovery:\n%s", output)
	}
	if !strings.Contains(output, "failed to resolve version-gate base ref main") {
		t.Fatalf("version gate reported the wrong Git discovery failure:\n%s", output)
	}
}

func TestVersionGateRejectsAnUnknownProduct(t *testing.T) {
	workspace, task := copyRootTask(t)

	output, err := runFileTaskWithArgs(task, workspace, []string{"nobody"}, nil)
	if err == nil {
		t.Fatalf("version gate accepted an unknown product:\n%s", output)
	}
	if !strings.Contains(output, "unknown product nobody") {
		t.Fatalf("version gate reported the wrong unknown-product failure:\n%s", output)
	}
}

func TestVersionGateUsesImmutableEnvironmentBaseline(t *testing.T) {
	workspace, task, fakeBin := versionGateFixture(t, versionGateOptions{baseVersion: "1.0.0", headVersion: "1.0.0"})
	command := exec.Command("git", "-C", workspace, "rev-parse", "main")
	commit, err := command.Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, base := range []string{strings.TrimSpace(string(commit)), strings.Repeat("0", 40)} {
		output, err := runFileTaskWithArgs(task, workspace, []string{"signer"}, []string{
			"BASELINE_REF=" + base,
			"PATH=" + fakeBin + string(os.PathListSeparator) + os.Getenv("PATH"),
			"OASDIFF_VERDICT=unchanged",
		})
		if base == strings.Repeat("0", 40) {
			if err == nil || !strings.Contains(output, "failed to resolve version-gate base ref") {
				t.Fatalf("missing immutable baseline did not fail closed: %v\n%s", err, output)
			}
		} else if err != nil {
			t.Fatalf("valid immutable baseline rejected: %v\n%s", err, output)
		}
	}
}

func TestVersionGateFailsClosedOnOASDiffOperationalErrorsEvenWithMajorBump(t *testing.T) {
	for _, failingCommand := range []string{"changelog", "breaking", "diff"} {
		t.Run(failingCommand, func(t *testing.T) {
			workspace, task, fakeBin := versionGateFixture(t, versionGateOptions{
				baseVersion: "1.0.0",
				headVersion: "2.0.0",
			})

			output, err := runFileTaskWithArgs(task, workspace, []string{"signer", "main"}, []string{
				"PATH=" + fakeBin + string(os.PathListSeparator) + os.Getenv("PATH"),
				"OASDIFF_FAIL_COMMAND=" + failingCommand,
			})
			if err == nil {
				t.Fatalf("version gate accepted %s operational failure behind a major bump:\n%s", failingCommand, output)
			}
			if !strings.Contains(output, "oasdiff "+failingCommand+" failed with status 73") {
				t.Fatalf("version gate reported the wrong %s operational failure:\n%s", failingCommand, output)
			}
		})
	}
}

// Oasdiff deliberately leaves closure changes out of its changelog. The gate
// must use only operation body/response SchemaDiff positions in the raw diff.
func TestVersionGateClosureDiffs(t *testing.T) {
	for _, tc := range []struct {
		name, direction, base, head, want string
		from, to                          any
		red                               bool
	}{
		{"request closure needs bump", "request", "0.10.0", "0.10.0", "needs at least a minor bump", nil, false, true},
		{"request closure minor before 1", "request", "0.10.0", "0.11.0", "surface=breaking", nil, false, false},
		{"request closure rejects minor after 1", "request", "1.0.0", "1.1.0", "needs at least a major bump", true, false, true},
		{"request closure major after 1", "request", "1.0.0", "2.0.0", "surface=breaking", nil, false, false},
		{"request opening minor", "request", "1.0.0", "1.1.0", "surface=changed", false, nil, false},
		{"response opening needs bump", "response", "0.10.0", "0.10.0", "needs at least a minor bump", false, nil, true},
		{"response opening minor before 1", "response", "0.10.0", "0.11.0", "surface=changed", false, nil, false},
		{"response opening minor after 1", "response", "1.0.0", "1.1.0", "surface=changed", false, true, false},
		{"response closure rejects minor", "response", "1.0.0", "1.1.0", "needs at least a major bump", nil, false, true},
		{"response closure major", "response", "1.0.0", "2.0.0", "surface=breaking", true, false, false},
		{"omitted to true remains open", "response", "0.10.0", "0.10.0", "surface=unchanged", nil, true, false},
		{"true to omitted remains open", "request", "0.10.0", "0.10.0", "surface=unchanged", true, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			closure := map[string]any{"additionalPropertiesAllowed": map[string]any{"from": tc.from, "to": tc.to}}
			// A nested union, record property, array and map value must remain visible.
			rows := map[string]any{"items": map[string]any{"additionalProperties": closure}}
			properties := map[string]any{"properties": map[string]any{"modified": map[string]any{"rows": rows}}}
			schema := map[string]any{"oneOf": map[string]any{"modified": []any{map[string]any{"diff": properties}}}}
			raw := closureOperationDiff(t, tc.direction, schema)
			checkClosureGate(t, tc.base, tc.head, raw, tc.red, tc.want)
		})
	}
	t.Run("examples defaults and info are data", func(t *testing.T) {
		lookalike := map[string]any{"additionalPropertiesAllowed": map[string]any{"from": nil, "to": false}}
		schema := map[string]any{"example": lookalike, "default": lookalike, "extensions": lookalike}
		checkClosureGate(t, "0.10.0", "0.10.0", closureOperationDiff(t, "response", schema), false, "surface=unchanged")
		checkClosureGate(t, "0.10.0", "0.10.0", `{"info":{"additionalPropertiesAllowed":{"from":null,"to":false}}}`, false, "surface=unchanged")
	})
	t.Run("malformed raw diff fails closed", func(t *testing.T) {
		checkClosureGate(t, "1.0.0", "2.0.0", "invalid JSON", true, "closure diff classification failed")
	})
}

func closureOperationDiff(t *testing.T, direction string, schema any) string {
	t.Helper()
	body := map[string]any{"content": map[string]any{"modified": map[string]any{"application/json": map[string]any{"schema": schema}}}}
	operation := map[string]any{"requestBody": body}
	if direction == "response" {
		operation = map[string]any{"responses": map[string]any{"modified": map[string]any{"default": body}}}
	}
	raw, err := json.Marshal(map[string]any{"paths": map[string]any{"modified": map[string]any{"/probe": map[string]any{"operations": map[string]any{"modified": map[string]any{"POST": operation}}}}}})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func checkClosureGate(t *testing.T, base, head, raw string, red bool, want string) {
	t.Helper()
	workspace, task, fakeBin := versionGateFixture(t, versionGateOptions{baseVersion: base, headVersion: head})
	output, err := runFileTaskWithArgs(task, workspace, []string{"signer", "main"}, []string{
		"PATH=" + fakeBin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"OASDIFF_VERDICT=unchanged", "OASDIFF_RAW_DIFF=" + raw,
	})
	if (err != nil) != red || !strings.Contains(output, want) {
		t.Fatalf("red=%v, want %q, err=%v:\n%s", red, want, err, output)
	}
}

// TestVersionGateVerdicts pins the classification, the pre-1.0 mode and the
// renumber escape in one table. The verdicts come from a fake oasdiff because
// the gate's contract is how it maps a verdict and a version pair onto an
// exit code, not how oasdiff reads YAML.
func TestVersionGateVerdicts(t *testing.T) {
	testCases := []struct {
		name            string
		baseSurface     string // file committed at the base; default public.gen.yaml
		baseVersionName string // file the base carries the version in; default contract/VERSION
		baseVersion     string
		headVersion     string
		renumber        string // contract/RENUMBERED_FROM in the working tree
		verdict         string // OASDIFF_VERDICT for the fake oasdiff; default changed
		wantRed         bool
		want            string
		wantAbsent      string
	}{
		{
			name:        "breaking with a major bump after 1.0",
			baseVersion: "1.0.0",
			headVersion: "2.0.0",
			verdict:     "breaking",
			want:        "signer: surface=breaking  version 1.0.0 -> 2.0.0 (major)",
		},
		{
			name:        "changed with a minor bump after 1.0",
			baseVersion: "1.0.0",
			headVersion: "1.1.0",
			want:        "signer: surface=changed  version 1.0.0 -> 1.1.0 (minor)",
		},
		{
			name:        "breaking with a patch bump after 1.0",
			baseVersion: "1.0.0",
			headVersion: "1.0.1",
			verdict:     "breaking",
			wantRed:     true,
			want:        "the published signer surface needs at least a major bump, got patch",
		},
		{
			name:        "minor bump with nothing behind it after 1.0",
			baseVersion: "1.0.0",
			headVersion: "1.1.0",
			verdict:     "unchanged",
			wantRed:     true,
			want:        "signer: minor bump with nothing behind it — patch is the most this can be",
		},
		{
			name:        "breaking with a patch bump on 0.x",
			baseVersion: "0.4.0",
			headVersion: "0.4.1",
			verdict:     "breaking",
			wantRed:     true,
			want:        "the published signer surface needs at least a minor bump, got patch",
		},
		{
			name:        "changed with a patch bump on 0.x",
			baseVersion: "0.4.0",
			headVersion: "0.4.1",
			wantRed:     true,
			want:        "the published signer surface needs at least a minor bump, got patch",
		},
		{
			name:        "any bump with an unchanged surface on 0.x",
			baseVersion: "0.4.0",
			headVersion: "0.4.1",
			verdict:     "unchanged",
			wantRed:     true,
			want:        "the signer surface is unchanged: a 0.x version does not move without a surface change",
		},
		{
			name:        "major out of 0.x",
			baseVersion: "0.4.0",
			headVersion: "1.0.0",
			verdict:     "breaking",
			wantRed:     true,
			want:        "signer: major out of 0.x is forbidden — the first publication is a renumber to 1.0.0, not a bump",
		},
		{
			name:        "backward move without RENUMBERED_FROM",
			baseVersion: "2.0.0",
			headVersion: "0.4.0",
			verdict:     "unchanged",
			wantRed:     true,
			want:        "contract version moved backwards: 2.0.0 -> 0.4.0",
		},
		{
			name:        "backward move with RENUMBERED_FROM",
			baseVersion: "2.0.0",
			headVersion: "0.4.0",
			renumber:    "2.0.0",
			verdict:     "unchanged",
			want:        "renumbered from 2.0.0 — remove signer/contract/RENUMBERED_FROM next release",
		},
		{
			name:        "RENUMBERED_FROM with a changed surface",
			baseVersion: "2.0.0",
			headVersion: "0.4.0",
			renumber:    "2.0.0",
			wantRed:     true,
			want:        "signer/contract/RENUMBERED_FROM requires an unchanged surface — remove the file or revert the surface",
		},
		{
			name:        "RENUMBERED_FROM naming another version",
			baseVersion: "2.0.0",
			headVersion: "0.4.0",
			renumber:    "1.9.9",
			verdict:     "unchanged",
			wantRed:     true,
			want:        "signer/contract/RENUMBERED_FROM says 1.9.9 but the base version is 2.0.0",
		},
		{
			// A completed renumber must not re-trigger its claim check when
			// the head and base versions already agree.
			name:        "RENUMBERED_FROM already consumed (head has caught up to base)",
			baseVersion: "2.0.0",
			headVersion: "2.0.0",
			renumber:    "1.9.9",
			verdict:     "unchanged",
			want:        "signer: surface=unchanged  version 2.0.0 -> 2.0.0 (none)",
			wantAbsent:  "but the base version is",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			workspace, task, fakeBin := versionGateFixture(t, versionGateOptions{
				baseSurfaceName: testCase.baseSurface,
				baseVersionName: testCase.baseVersionName,
				baseVersion:     testCase.baseVersion,
				headVersion:     testCase.headVersion,
				renumberFrom:    testCase.renumber,
			})

			environment := []string{
				"PATH=" + fakeBin + string(os.PathListSeparator) + os.Getenv("PATH"),
				"OASDIFF_VERDICT=" + testCase.verdict,
			}
			output, err := runFileTaskWithArgs(task, workspace, []string{"signer", "main"}, environment)
			if testCase.wantRed && err == nil {
				t.Fatalf("version gate accepted an invalid bump:\n%s", output)
			}
			if !testCase.wantRed && err != nil {
				t.Fatalf("version gate rejected a valid bump: %v\n%s", err, output)
			}
			if !strings.Contains(output, testCase.want) {
				t.Fatalf("version gate output misses %q:\n%s", testCase.want, output)
			}
			if testCase.wantAbsent != "" && strings.Contains(output, testCase.wantAbsent) {
				t.Fatalf("version gate output must not carry %q:\n%s", testCase.wantAbsent, output)
			}
		})
	}
}

func TestSurfacesRequireBearerExceptCreateSession(t *testing.T) {
	for _, name := range []string{"contract/internal.spec.yaml", "contract/public.spec.yaml", "internal.gen.yaml", "public.gen.yaml"} {
		doc := readYAMLMap(t, name)
		if !reflect.DeepEqual(doc["security"], []any{map[string]any{"Auth": []any{}}}) {
			t.Errorf("%s root security = %#v", name, doc["security"])
		}
		components, _ := doc["components"].(map[string]any)
		schemes, _ := components["securitySchemes"].(map[string]any)
		if !reflect.DeepEqual(schemes, map[string]any{"Auth": map[string]any{"type": "http", "scheme": "bearer"}}) {
			t.Errorf("%s security schemes = %#v", name, schemes)
		}
	}
}

func TestSourceSurfacesShareUnprefixedResources(t *testing.T) {
	internal := readYAMLMap(t, "contract/internal.spec.yaml")
	public := readYAMLMap(t, "contract/public.spec.yaml")

	if got := firstServerURL(t, internal); got != "http://signer" {
		t.Fatalf("internal server URL = %q; want %q", got, "http://signer")
	}
	if got := firstServerURL(t, public); got != "/v1" {
		t.Fatalf("public server URL = %q; want %q", got, "/v1")
	}

	internalRefs := pathRefs(t, internal)
	publicRefs := pathRefs(t, public)
	if !reflect.DeepEqual(internalRefs, publicRefs) {
		t.Fatalf("surface resource refs differ:\ninternal: %#v\npublic: %#v", internalRefs, publicRefs)
	}
	if !reflect.DeepEqual(internalRefs, expectedResourceRefs) {
		t.Fatalf("source resource refs = %#v; want %#v", internalRefs, expectedResourceRefs)
	}
	for path := range internalRefs {
		if strings.HasPrefix(path, "/v1/") || path == "/v1" {
			t.Fatalf("source path %q contains the public mount prefix", path)
		}
	}
}

func TestOperationAccessMatrix(t *testing.T) {
	internal := readYAMLMap(t, "contract/internal.spec.yaml")
	public := readYAMLMap(t, "contract/public.spec.yaml")
	internalRefs := pathRefs(t, internal)
	publicRefs := pathRefs(t, public)

	seenIDs := make(map[string]string, len(expectedOperationIDs))
	gotOperations := make(map[string]string, len(expectedOperationIDs))
	for path, internalRef := range internalRefs {
		publicRef := publicRefs[path]
		internalResource := readYAMLMap(t, filepath.Join("contract", strings.TrimPrefix(internalRef, "./")))
		publicResource := readYAMLMap(t, filepath.Join("contract", strings.TrimPrefix(publicRef, "./")))
		if !reflect.DeepEqual(internalResource, publicResource) {
			t.Fatalf("resolved resource %q differs between surfaces", path)
		}

		for method, value := range internalResource {
			upperMethod := strings.ToUpper(method)
			if !isHTTPMethod(upperMethod) {
				continue
			}
			operation, ok := value.(map[string]any)
			if !ok {
				t.Fatalf("%s %s is not an operation object", upperMethod, path)
			}
			if _, exists := operation["security"]; exists && operation["operationId"] != "createSession" {
				t.Fatalf("%s %s declares operation-level security", upperMethod, path)
			}
			if operation["operationId"] == "createSession" {
				if !reflect.DeepEqual(operation["security"], []any{}) {
					t.Error("createSession must be anonymous")
				}
			} else {
				params, _ := operation["parameters"].([]any)
				found := false
				for _, v := range params {
					ref, _ := v.(map[string]any)["$ref"].(string)
					if strings.Contains(ref, "signer_activity.yaml") {
						found = true
					}
				}
				if !found {
					t.Errorf("%s %s lacks activity header", method, path)
				}
				responses := operation["responses"].(map[string]any)
				for _, code := range []string{"401", "403"} {
					if responses[code] == nil {
						t.Errorf("%s %s lacks %s", method, path, code)
					}
				}
			}
			operationID, ok := operation["operationId"].(string)
			if !ok || operationID == "" {
				t.Fatalf("%s %s has no stable operationId", upperMethod, path)
			}
			key := upperMethod + " " + path
			if previous, duplicate := seenIDs[operationID]; duplicate {
				t.Fatalf("operationId %q is reused by %s and %s", operationID, previous, key)
			}
			seenIDs[operationID] = key
			gotOperations[key] = operationID
		}
	}

	if !reflect.DeepEqual(gotOperations, expectedOperationIDs) {
		t.Fatalf("operations = %#v; want %#v", gotOperations, expectedOperationIDs)
	}
}

func TestRequestBodyOperationAllowlist(t *testing.T) {
	requestSchemaRefs := map[string]string{
		"POST /sessions": "../../schemas/session/create_session_request.yaml#/components/schemas/CreateSessionRequest",
		"POST /sessions/current/actions/verify-totp": "../../../../schemas/session/verify_current_session_totp_request.yaml#/components/schemas/VerifyCurrentSessionTOTPRequest",
		"POST /sessions/current/actions/activate":    "../../../../schemas/session/activate_current_session_request.yaml#/components/schemas/ActivateCurrentSessionRequest",
		"POST /me/totp/setup/actions/confirm":        "../../../../../schemas/auth/confirm_me_totp_setup_request.yaml#/components/schemas/ConfirmMeTOTPSetupRequest",
		"POST /me/totp/actions/disable":              "../../../../schemas/auth/disable_me_totp_request.yaml#/components/schemas/DisableMeTOTPRequest",
		"POST /me/actions/change-password":           "../../../schemas/auth/change_me_password_request.yaml#/components/schemas/ChangeMePasswordRequest",
		"POST /users":                                "../../schemas/user/create_user_request.yaml#/components/schemas/CreateUserRequest",
		"POST /users/{user_id}/actions/reset-access": "../../../../schemas/user/reset_user_access_request.yaml#/components/schemas/ResetUserAccessRequest",
		"POST /users/{user_id}/actions/delete":       "../../../../schemas/user/delete_user_request.yaml#/components/schemas/DeleteUserRequest",
		"PUT /auth-settings":                         "../../schemas/auth/update_auth_settings_request.yaml#/components/schemas/UpdateAuthSettingsRequest",

		"POST /hub-pairing/actions/begin":       "../../../schemas/pairing/begin_hub_pairing_request.yaml#/components/schemas/BeginHubPairingRequest",
		"PUT /settings":                         "../schemas/settings/update_settings_request.yaml#/components/schemas/UpdateSettingsRequest",
		"PUT /settings/rpc-sources/{chain_gid}": "../schemas/settings/rpc_source.yaml#/components/schemas/ReplaceRPCSourceRequest",

		"POST /invitations/{invitation_id}/actions/accept": "../schemas/invitation/accept_invitation_request.yaml#/components/schemas/AcceptInvitationRequest",
		"POST /invitations/{invitation_id}/actions/revoke": "../schemas/invitation/revoke_invitation_request.yaml#/components/schemas/RevokeInvitationRequest",
		"POST /vaults/{vault_id}/actions/confirm-removal":  "../schemas/vault/confirm_removal_request.yaml#/components/schemas/ConfirmRemovalRequest",
	}
	// A first version's acceptance takes no body; a later version's needs one,
	// which the service, not the schema, requires by the invitation's kind.
	optionalRequestBodies := map[string]bool{"POST /invitations/{invitation_id}/actions/accept": true}
	for key := range expectedOperationIDs {
		method, path, ok := strings.Cut(key, " ")
		if !ok {
			t.Fatalf("invalid expected operation key %q", key)
		}
		operation := sourceOperation(t, method, path)
		requestBody, hasRequestBody := operation["requestBody"]
		wantRef, accepted := requestSchemaRefs[key]
		if !accepted {
			if hasRequestBody {
				t.Errorf("%s declares a request body: %#v", key, requestBody)
			}
			continue
		}

		body, ok := requestBody.(map[string]any)
		if !hasRequestBody || !ok {
			t.Fatalf("%s request body = %#v; want an object", key, requestBody)
		}
		if required, _ := body["required"].(bool); required == optionalRequestBodies[key] {
			t.Fatalf("%s request body required = %v; want %v", key, required, !optionalRequestBodies[key])
		}
		content, ok := body["content"].(map[string]any)
		if !ok || len(content) != 1 {
			t.Fatalf("%s content = %#v; want only application/json", key, body["content"])
		}
		jsonContent, ok := content["application/json"].(map[string]any)
		if !ok {
			t.Fatalf("%s has no application/json request body", key)
		}
		schema, ok := jsonContent["schema"].(map[string]any)
		if !ok {
			t.Fatalf("%s request schema = %#v; want a named schema ref", key, jsonContent["schema"])
		}
		if got := schema["$ref"]; got != wantRef {
			t.Fatalf("%s request schema ref = %#v; want %q", key, got, wantRef)
		}
	}

	request := schemaComponent(t,
		"contract/schemas/pairing/begin_hub_pairing_request.yaml", "BeginHubPairingRequest")
	properties, ok := request["properties"].(map[string]any)
	if !ok || len(properties) != 1 {
		t.Fatalf("BeginHubPairingRequest properties = %#v; want only enrollment_token", request["properties"])
	}
	token, ok := properties["enrollment_token"].(map[string]any)
	if !ok {
		t.Fatalf("BeginHubPairingRequest enrollment_token = %#v; want a schema", properties["enrollment_token"])
	}
	if got := stringSlice(t, request["required"]); !reflect.DeepEqual(got, []string{"enrollment_token"}) {
		t.Fatalf("BeginHubPairingRequest required = %#v; want only enrollment_token", got)
	}
	if additional, ok := request["additionalProperties"].(bool); !ok || additional {
		t.Fatalf("BeginHubPairingRequest additionalProperties = %#v; want false", request["additionalProperties"])
	}
	if token["type"] != "string" || token["writeOnly"] != true {
		t.Fatalf("enrollment_token = %#v; want a write-only string", token)
	}
	if minimum, ok := token["minLength"].(int); !ok || minimum != 1 {
		t.Fatalf("enrollment_token minLength = %#v; want 1", token["minLength"])
	}
	if maximum, ok := token["maxLength"].(int); !ok || maximum <= 0 {
		t.Fatalf("enrollment_token maxLength = %#v; want a positive bound", token["maxLength"])
	}

	settings := schemaComponent(t,
		"contract/schemas/settings/update_settings_request.yaml", "UpdateSettingsRequest")
	settingsProperties, ok := settings["properties"].(map[string]any)
	if !ok || len(settingsProperties) != 2 {
		t.Fatalf("UpdateSettingsRequest properties = %#v; want only name and max_accounts", settings["properties"])
	}
	settingsName, ok := settingsProperties["name"].(map[string]any)
	if !ok {
		t.Fatalf("UpdateSettingsRequest name = %#v; want a schema", settingsProperties["name"])
	}
	settingsMaxAccounts, ok := settingsProperties["max_accounts"].(map[string]any)
	if !ok {
		t.Fatalf("UpdateSettingsRequest max_accounts = %#v; want a schema", settingsProperties["max_accounts"])
	}
	if required, hasRequired := settings["required"]; hasRequired {
		t.Fatalf("UpdateSettingsRequest required = %#v; want a partial update with no required field", required)
	}
	if minimum, ok := settings["minProperties"].(int); !ok || minimum != 1 {
		t.Fatalf("UpdateSettingsRequest minProperties = %#v; want 1 (an empty object is invalid)", settings["minProperties"])
	}
	if additional, ok := settings["additionalProperties"].(bool); !ok || additional {
		t.Fatalf("UpdateSettingsRequest additionalProperties = %#v; want false", settings["additionalProperties"])
	}
	if settingsName["type"] != "string" {
		t.Fatalf("UpdateSettingsRequest name = %#v; want a string", settingsName)
	}
	if minimum, ok := settingsName["minLength"].(int); !ok || minimum != 1 {
		t.Fatalf("UpdateSettingsRequest name minLength = %#v; want 1", settingsName["minLength"])
	}
	if maximum, ok := settingsName["maxLength"].(int); !ok || maximum != 64 {
		t.Fatalf("UpdateSettingsRequest name maxLength = %#v; want 64", settingsName["maxLength"])
	}
	if settingsMaxAccounts["type"] != "integer" || settingsMaxAccounts["format"] != "int64" {
		t.Fatalf("UpdateSettingsRequest max_accounts = %#v; want int64", settingsMaxAccounts)
	}
	if minimum, ok := settingsMaxAccounts["minimum"].(int); !ok || minimum != 1 {
		t.Fatalf("UpdateSettingsRequest max_accounts minimum = %#v; want 1", settingsMaxAccounts["minimum"])
	}
	if maximum, ok := settingsMaxAccounts["maximum"].(int); !ok || maximum != 1000000 {
		t.Fatalf("UpdateSettingsRequest max_accounts maximum = %#v; want 1000000", settingsMaxAccounts["maximum"])
	}

	settingsItem := schemaComponent(t, "contract/schemas/settings/settings.yaml", "Settings")
	itemProperties, ok := settingsItem["properties"].(map[string]any)
	if !ok || len(itemProperties) != 3 {
		t.Fatalf("Settings properties = %#v; want only name, max_accounts, and updated_at", settingsItem["properties"])
	}
	if got := stringSlice(t, settingsItem["required"]); !reflect.DeepEqual(got, []string{"max_accounts", "updated_at"}) {
		t.Fatalf("Settings required = %#v; want max_accounts and updated_at only — name is absent until set", got)
	}
	itemName, ok := itemProperties["name"].(map[string]any)
	if !ok {
		t.Fatalf("Settings name = %#v; want a schema", itemProperties["name"])
	}
	itemMaxAccounts, ok := itemProperties["max_accounts"].(map[string]any)
	if !ok {
		t.Fatalf("Settings max_accounts = %#v; want a schema", itemProperties["max_accounts"])
	}
	if minimum, ok := itemName["minLength"].(int); !ok || minimum != 1 {
		t.Fatalf("Settings name minLength = %#v; want 1", itemName["minLength"])
	}
	if maximum, ok := itemName["maxLength"].(int); !ok || maximum != 64 {
		t.Fatalf("Settings name maxLength = %#v; want 64", itemName["maxLength"])
	}
	if minimum, ok := itemMaxAccounts["minimum"].(int); !ok || minimum != 1 {
		t.Fatalf("Settings max_accounts minimum = %#v; want 1", itemMaxAccounts["minimum"])
	}
	if maximum, ok := itemMaxAccounts["maximum"].(int); !ok || maximum != 1000000 {
		t.Fatalf("Settings max_accounts maximum = %#v; want 1000000", itemMaxAccounts["maximum"])
	}
}

func TestManagerListsUseSharedTypedPagination(t *testing.T) {
	for key, wantRefs := range expectedListPaginationRefs {
		method, path, _ := strings.Cut(key, " ")
		operation := sourceOperation(t, method, path)
		parameters, ok := operation["parameters"].([]any)
		if !ok {
			t.Fatalf("%s parameters = %#v; want shared pagination refs", key, operation["parameters"])
		}
		gotRefs := make([]string, 0, len(parameters))
		for _, value := range parameters {
			parameter, ok := value.(map[string]any)
			if !ok {
				t.Fatalf("%s parameter = %#v; want a ref object", key, value)
			}
			ref, ok := parameter["$ref"].(string)
			if !ok {
				t.Fatalf("%s parameter = %#v; want a shared ref", key, value)
			}
			if !strings.Contains(ref, "signer_activity.yaml") {
				gotRefs = append(gotRefs, ref)
			}
		}
		if !reflect.DeepEqual(gotRefs, wantRefs) {
			t.Fatalf("%s pagination refs = %#v; want %#v", key, gotRefs, wantRefs)
		}
	}

	limit := parameterComponent(t, "contract/parameters/query/limit.yaml", "limit")
	assertIntegerPaginationParameter(t, limit, "limit", 30)
	limitSchema := limit["schema"].(map[string]any)
	if _, exists := limitSchema["maximum"]; exists {
		t.Fatal("limit declares a schema maximum; over-max values must be clamped")
	}
	page := parameterComponent(t, "contract/parameters/query/page.yaml", "page")
	assertIntegerPaginationParameter(t, page, "page", 1)

	sortDoc := readYAMLMap(t, "contract/parameters/query/sort.yaml")
	components := sortDoc["components"].(map[string]any)
	parameters := components["parameters"].(map[string]any)
	for _, name := range []string{"invitationSort", "vaultSort", "accountSort", "transactionSort", "auditEventSort"} {
		parameter, ok := parameters[name].(map[string]any)
		if !ok {
			t.Fatalf("sort parameter %s is absent", name)
		}
		if parameter["name"] != "sort" || parameter["in"] != "query" {
			t.Fatalf("sort parameter %s = %#v; want query parameter named sort", name, parameter)
		}
		schema, ok := parameter["schema"].(map[string]any)
		if !ok || schema["type"] != "string" {
			t.Fatalf("sort parameter %s schema = %#v; want a string enum", name, parameter["schema"])
		}
		enumValues := stringSlice(t, schema["enum"])
		if len(enumValues) == 0 {
			t.Fatalf("sort parameter %s has no closed enum", name)
		}
		defaultValue, ok := schema["default"].(string)
		if !ok || !slicesContain(enumValues, defaultValue) {
			t.Fatalf("sort parameter %s default = %#v; want one of %#v", name, schema["default"], enumValues)
		}
	}
}

func TestManagerSchemasExposeBindingsButNotSecretsOrArtifactBytes(t *testing.T) {
	wantRequired := map[string]struct {
		path   string
		fields []string
	}{
		"Vault": {
			path:   "contract/schemas/vault/vault.yaml",
			fields: []string{"vault_id", "state", "vault_hash", "sequence", "participants", "access_rule", "own_seat", "membership", "received_at", "replacement_in_progress", "version_conflict", "removal_offers"},
		},
		"Invitation": {
			path:   "contract/schemas/invitation/invitation.yaml",
			fields: []string{"invitation_id", "kind", "vault_id", "sequence", "vault_hash", "state", "seats", "removed_participants", "warnings", "accounts_losing_signing_count", "accounts_at_risk_hash", "access_rule", "received_at", "expires_at"},
		},
		"Account": {
			path:   "contract/schemas/account/account.yaml",
			fields: []string{"account_id", "vault_id", "address_format", "chain_family", "suite", "key_epoch", "state", "created_at", "updated_at"},
		},
		"Transaction": {
			path:   "contract/schemas/transaction/transaction.yaml",
			fields: []string{"transaction_id", "account_id", "kind", "chain_gid", "view", "result_form", "digests", "intent_hash", "state", "received_at", "expires_at", "created_at", "updated_at"},
		},
		"AuditEvent": {
			path:   "contract/schemas/audit_event/audit_event.yaml",
			fields: []string{"actor", "audit_event_id", "signer_id", "sequence", "event_type", "event_payload_hash", "canonical_hash", "created_at"},
		},
	}
	for name, expected := range wantRequired {
		schema := schemaComponent(t, expected.path, name)
		got := stringSlice(t, schema["required"])
		sort.Strings(got)
		want := append([]string(nil), expected.fields...)
		sort.Strings(want)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s required fields = %#v; want %#v", name, got, want)
		}
	}

	forbidden := map[string]struct{}{
		"canonical_bytes": {}, "ciphertext": {}, "decision_artifact_bytes": {},
		"dsn": {}, "encrypted_share": {}, "identity_signature": {}, "key_material": {},
		"master_key": {}, "master_key_path": {}, "raw_transaction": {},
		"result_payload_bytes": {}, "sealed_bytes": {}, "sealed_encryption_key": {},
		"sealed_identity_key": {}, "share": {}, "shares": {},
	}
	tokenOccurrences := 0
	err := filepath.WalkDir("contract/schemas", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || filepath.Ext(path) != ".yaml" {
			return nil
		}
		doc := readYAMLMap(t, path)
		walkYAMLProperties(doc, func(property string) {
			if property == "enrollment_token" {
				tokenOccurrences++
				if filepath.ToSlash(path) != "contract/schemas/pairing/begin_hub_pairing_request.yaml" {
					t.Errorf("raw enrollment token appears outside the one write-only request: %s", path)
				}
			}
			if _, disallowed := forbidden[property]; disallowed {
				t.Errorf("sensitive property %q is exposed by %s", property, path)
			}
		})
		return nil
	})
	if err != nil {
		t.Fatalf("walk authored schemas: %v", err)
	}
	if tokenOccurrences != 1 {
		t.Fatalf("enrollment_token property occurrences = %d; want exactly 1", tokenOccurrences)
	}
}

// TestInvitationsAreTheirOwnResource pins the invitation shape: an invitation
// names one vault version and has its own id, while the vault filter keeps its
// closed four states.
func TestInvitationsAreTheirOwnResource(t *testing.T) {
	parameter := parameterComponent(t, "contract/parameters/path/invitation_id.yaml", "InvitationId")
	parameterSchema, ok := parameter["schema"].(map[string]any)
	if !ok || parameterSchema["type"] != "string" || parameterSchema["format"] != "uuid" {
		t.Fatalf("InvitationId schema = %#v; want string uuid", parameter["schema"])
	}

	vaultStates := parameterComponent(t, "contract/parameters/query/vaults_filter.yaml", "vaultStates")["schema"].(map[string]any)["items"].(map[string]any)
	if got, want := stringSlice(t, vaultStates["enum"]), []string{"invited", "accepted", "rejected", "expired"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("vault state filter enum = %#v; want exactly %v in this order", got, want)
	}

	for _, tc := range []struct{ path, name, property, ref string }{
		{"contract/schemas/invitation/list_invitations_response.yaml", "ListInvitationsResponse", "items", "./invitation.yaml#/components/schemas/Invitation"},
		{"contract/schemas/invitation/invitation_response.yaml", "InvitationResponse", "item", "./invitation.yaml#/components/schemas/Invitation"},
		{"contract/schemas/vault/vault_response.yaml", "VaultResponse", "item", "./vault.yaml#/components/schemas/Vault"},
	} {
		property, ok := schemaComponent(t, tc.path, tc.name)["properties"].(map[string]any)[tc.property].(map[string]any)
		if !ok {
			t.Fatalf("%s.%s is not a property", tc.name, tc.property)
		}
		if items, isArray := property["items"].(map[string]any); isArray {
			property = items
		}
		if got := property["$ref"]; got != tc.ref {
			t.Fatalf("%s.%s ref = %#v; want %q", tc.name, tc.property, got, tc.ref)
		}
	}

	// Kinds, states, warnings and membership admit future values.
	invitation := schemaComponent(t, "contract/schemas/invitation/invitation.yaml", "Invitation")["properties"].(map[string]any)
	warning := schemaComponent(t, "contract/schemas/invitation/invitation_warning.yaml", "InvitationWarning")["properties"].(map[string]any)
	vault := schemaComponent(t, "contract/schemas/vault/vault.yaml", "Vault")["properties"].(map[string]any)
	for name, schema := range map[string]map[string]any{
		"Invitation.kind":        invitation["kind"].(map[string]any),
		"Invitation.decision":    invitation["decision"].(map[string]any),
		"InvitationState":        schemaComponent(t, "contract/schemas/invitation/invitation_state.yaml", "InvitationState"),
		"InvitationWarning.kind": warning["kind"].(map[string]any),
		"Vault.membership":       vault["membership"].(map[string]any),
		"VaultState":             schemaComponent(t, "contract/schemas/vault/vault_state.yaml", "VaultState"),
		"AccountState":           schemaComponent(t, "contract/schemas/account/account_state.yaml", "AccountState"),
		"ChainFamily":            schemaComponent(t, "contract/schemas/common/chain_family.yaml", "ChainFamily"),
		"AddressFormat":          schemaComponent(t, "contract/schemas/common/address_format.yaml", "AddressFormat"),
	} {
		if _, closed := schema["enum"]; closed || schema["type"] != "string" {
			t.Errorf("%s = %#v; want an open string", name, schema)
		}
	}
}

func TestManagerWireConstraintsMatchCoreAndHub(t *testing.T) {
	t.Run("pending pairing carries challenge", func(t *testing.T) {
		pending := schemaComponent(t,
			"contract/schemas/pairing/pending_hub_pairing.yaml", "PendingHubPairing")
		required := stringSlice(t, pending["required"])
		if !slicesContain(required, "challenge") {
			t.Fatalf("PendingHubPairing required = %#v; want challenge", required)
		}
		properties := pending["properties"].(map[string]any)
		challenge, ok := properties["challenge"].(map[string]any)
		if !ok {
			t.Fatalf("PendingHubPairing challenge = %#v; want a named schema ref", properties["challenge"])
		}
		if got, want := challenge["$ref"], "./enrollment_challenge.yaml#/components/schemas/EnrollmentChallenge"; got != want {
			t.Fatalf("PendingHubPairing challenge ref = %#v; want %q", got, want)
		}

		enrollmentChallenge := schemaComponent(t,
			"contract/schemas/pairing/enrollment_challenge.yaml", "EnrollmentChallenge")
		if enrollmentChallenge["type"] != "string" || enrollmentChallenge["format"] != "byte" {
			t.Fatalf("EnrollmentChallenge = %#v; want base64-encoded opaque bytes", enrollmentChallenge)
		}
		if minimum, ok := enrollmentChallenge["minLength"].(int); !ok || minimum != 1 {
			t.Fatalf("EnrollmentChallenge minLength = %#v; want 1", enrollmentChallenge["minLength"])
		}

		beginResponse := schemaComponent(t,
			"contract/schemas/pairing/begin_hub_pairing_response.yaml", "BeginHubPairingResponse")
		beginItem := beginResponse["properties"].(map[string]any)["item"].(map[string]any)
		if got, want := beginItem["$ref"], "./pending_hub_pairing.yaml#/components/schemas/PendingHubPairing"; got != want {
			t.Fatalf("BeginHubPairingResponse item ref = %#v; want %q", got, want)
		}

		pairing := schemaComponent(t, "contract/schemas/pairing/hub_pairing.yaml", "HubPairing")
		variants, ok := pairing["oneOf"].([]any)
		if !ok {
			t.Fatalf("HubPairing oneOf = %#v; want state-specific projections", pairing["oneOf"])
		}
		pendingRef := "./pending_hub_pairing.yaml#/components/schemas/PendingHubPairing"
		foundPending := false
		for _, value := range variants {
			variant, ok := value.(map[string]any)
			if ok && variant["$ref"] == pendingRef {
				foundPending = true
			}
		}
		if !foundPending {
			t.Fatalf("HubPairing variants = %#v; want pending projection %q", variants, pendingRef)
		}
	})

	t.Run("transaction hash stays chain-specific", func(t *testing.T) {
		transaction := schemaComponent(t,
			"contract/schemas/transaction/transaction.yaml", "Transaction")
		properties := transaction["properties"].(map[string]any)
		transactionHash := properties["transaction_hash"].(map[string]any)
		if got, want := transactionHash["$ref"], "./transaction_hash.yaml#/components/schemas/TransactionHash"; got != want {
			t.Fatalf("Transaction transaction_hash ref = %#v; want %q", got, want)
		}
		resultHash := properties["result_payload_hash"].(map[string]any)
		if got, want := resultHash["$ref"], "../common/hash.yaml#/components/schemas/Hash"; got != want {
			t.Fatalf("Transaction result_payload_hash ref = %#v; want %q", got, want)
		}

		schema := schemaComponent(t,
			"contract/schemas/transaction/transaction_hash.yaml", "TransactionHash")
		if schema["type"] != "string" {
			t.Fatalf("TransactionHash type = %#v; want string", schema["type"])
		}
		if minimum, ok := schema["minLength"].(int); !ok || minimum != 1 {
			t.Fatalf("TransactionHash minLength = %#v; want 1", schema["minLength"])
		}
		if pattern, restricted := schema["pattern"]; restricted {
			t.Fatalf("TransactionHash pattern = %#v; chain-specific hashes must remain opaque", pattern)
		}
	})

	t.Run("audit sequence and payload hash match core", func(t *testing.T) {
		audit := schemaComponent(t, "contract/schemas/audit_event/audit_event.yaml", "AuditEvent")
		properties := audit["properties"].(map[string]any)
		sequence := properties["sequence"].(map[string]any)
		if got, ok := sequence["minimum"].(int); !ok || got != 0 {
			t.Fatalf("AuditEvent sequence minimum = %#v; want 0", sequence["minimum"])
		}
		payloadHash := properties["event_payload_hash"].(map[string]any)
		if got, want := payloadHash["$ref"], "./audit_event_payload_hash.yaml#/components/schemas/AuditEventPayloadHash"; got != want {
			t.Fatalf("AuditEvent event_payload_hash ref = %#v; want %q", got, want)
		}
		canonicalHash := properties["canonical_hash"].(map[string]any)
		if got, want := canonicalHash["$ref"], "../common/hash.yaml#/components/schemas/Hash"; got != want {
			t.Fatalf("AuditEvent canonical_hash ref = %#v; want %q", got, want)
		}

		schema := schemaComponent(t,
			"contract/schemas/audit_event/audit_event_payload_hash.yaml", "AuditEventPayloadHash")
		if got, want := schema["pattern"], "^(sha256:[0-9a-f]{64})?$"; got != want {
			t.Fatalf("AuditEventPayloadHash pattern = %#v; want %q", got, want)
		}
	})

	t.Run("pairing begin 422 names the signer-name problem", func(t *testing.T) {
		begin := sourceOperation(t, "POST", "/hub-pairing/actions/begin")
		responses, ok := begin["responses"].(map[string]any)
		if !ok {
			t.Fatalf("begin responses = %#v; want an object", begin["responses"])
		}
		if _, exists := responses["412"]; exists {
			t.Fatal("begin still declares 412; the signer-name precondition moved to 422 in 2.0.0")
		}
		refMap, ok := responses["422"].(map[string]any)
		if !ok {
			t.Fatalf("begin 422 = %#v; want a response $ref", responses["422"])
		}
		if got, want := refMap["$ref"], "../../../responses/problems/precondition.yaml#/components/responses/precondition"; got != want {
			t.Fatalf("begin 422 ref = %#v; want %q", got, want)
		}

		for key := range expectedOperationIDs {
			method, path, _ := strings.Cut(key, " ")
			other := sourceOperation(t, method, path)
			otherResponses, ok := other["responses"].(map[string]any)
			if !ok {
				t.Fatalf("%s responses = %#v; want an object", key, other["responses"])
			}
			if _, exists := otherResponses["412"]; exists {
				t.Errorf("%s declares a 412; no operation carries a 412 any more", key)
			}
		}
	})

	t.Run("hub name status is unknown accepted or conflict", func(t *testing.T) {
		hubNameStatus := schemaComponent(t, "contract/schemas/status/hub_name_status.yaml", "HubNameStatus")
		if got, want := stringSlice(t, hubNameStatus["enum"]), []string{"unknown", "accepted", "conflict"}; !reflect.DeepEqual(got, want) {
			t.Fatalf("HubNameStatus enum = %#v; want exactly %v in this order", got, want)
		}
	})

	t.Run("status requires both names and their status", func(t *testing.T) {
		status := schemaComponent(t, "contract/schemas/status/status.yaml", "Status")
		required := stringSlice(t, status["required"])
		for _, field := range []string{"name", "hub_name", "hub_name_status"} {
			if !slicesContain(required, field) {
				t.Errorf("Status required = %#v; want %s among them", required, field)
			}
		}
	})
}

func TestPreApprovalDecisionSourceHasNoPolicyValue(t *testing.T) {
	decisionSource := schemaComponent(t,
		"contract/schemas/common/decision_source.yaml", "DecisionSource")
	if got, want := stringSlice(t, decisionSource["enum"]), []string{"manager"}; !reflect.DeepEqual(got, want) {
		t.Errorf("DecisionSource enum = %#v; want %#v before policy approval", got, want)
	}

	decisionViews := map[string]string{
		"contract/schemas/transaction/transaction.yaml": "Transaction",
		"contract/schemas/audit_event/audit_event.yaml": "AuditEvent",
	}
	for path, name := range decisionViews {
		schema := schemaComponent(t, path, name)
		properties := schema["properties"].(map[string]any)
		source, ok := properties["decision_source"].(map[string]any)
		if !ok {
			t.Errorf("%s has no decision_source projection", name)
			continue
		}
		if got, want := source["$ref"], "../common/decision_source.yaml#/components/schemas/DecisionSource"; got != want {
			t.Errorf("%s decision_source ref = %#v; want %q", name, got, want)
		}
	}

}

func TestGeneratedBundlesMatchTheSourceOperationSurface(t *testing.T) {
	for _, name := range []string{"internal.gen.yaml", "public.gen.yaml"} {
		t.Run(name, func(t *testing.T) {
			doc := readYAMLMap(t, name)
			operations := bundledOperations(t, doc)
			if !reflect.DeepEqual(operations, expectedOperationIDs) {
				t.Fatalf("generated operations = %#v; want %#v", operations, expectedOperationIDs)
			}
		})
	}
}

func readYAMLMap(t *testing.T, name string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	var value map[string]any
	if err := yaml.Unmarshal(data, &value); err != nil {
		t.Fatalf("decode %s: %v", name, err)
	}
	return value
}

func firstServerURL(t *testing.T, doc map[string]any) string {
	t.Helper()
	servers, ok := doc["servers"].([]any)
	if !ok || len(servers) != 1 {
		t.Fatalf("servers = %#v; want exactly one server", doc["servers"])
	}
	server, ok := servers[0].(map[string]any)
	if !ok {
		t.Fatalf("server = %#v; want an object", servers[0])
	}
	url, ok := server["url"].(string)
	if !ok {
		t.Fatalf("server url = %#v; want a string", server["url"])
	}
	return url
}

func pathRefs(t *testing.T, doc map[string]any) map[string]string {
	t.Helper()
	paths, ok := doc["paths"].(map[string]any)
	if !ok {
		t.Fatalf("paths = %#v; want a mapping", doc["paths"])
	}
	refs := make(map[string]string, len(paths))
	for path, value := range paths {
		pathItem, ok := value.(map[string]any)
		if !ok {
			t.Fatalf("path %q = %#v; want an object", path, value)
		}
		ref, ok := pathItem["$ref"].(string)
		if !ok || ref == "" {
			t.Fatalf("path %q has no resource $ref", path)
		}
		refs[path] = ref
	}
	return refs
}

func bundledOperations(t *testing.T, doc map[string]any) map[string]string {
	t.Helper()
	paths, ok := doc["paths"].(map[string]any)
	if !ok {
		t.Fatalf("paths = %#v; want a mapping", doc["paths"])
	}
	operations := make(map[string]string, len(expectedOperationIDs))
	for path, value := range paths {
		pathItem, ok := value.(map[string]any)
		if !ok {
			t.Fatalf("path %q = %#v; want an object", path, value)
		}
		for method, operationValue := range pathItem {
			upperMethod := strings.ToUpper(method)
			if !isHTTPMethod(upperMethod) {
				continue
			}
			operation, ok := operationValue.(map[string]any)
			if !ok {
				t.Fatalf("%s %s is not an operation object", upperMethod, path)
			}
			if _, exists := operation["security"]; exists && operation["operationId"] != "createSession" {
				t.Fatalf("%s %s declares operation-level security", upperMethod, path)
			}
			operationID, ok := operation["operationId"].(string)
			if !ok || operationID == "" {
				t.Fatalf("%s %s has no operationId", upperMethod, path)
			}
			operations[upperMethod+" "+path] = operationID
		}
	}
	return operations
}

func isHTTPMethod(method string) bool {
	methods := []string{"DELETE", "GET", "HEAD", "OPTIONS", "PATCH", "POST", "PUT", "TRACE"}
	index := sort.SearchStrings(methods, method)
	return index < len(methods) && methods[index] == method
}

func containsAuthName(name string) bool {
	lower := strings.ToLower(name)
	return strings.Contains(lower, "auth") || strings.Contains(lower, "security")
}

func sourceOperation(t *testing.T, method, path string) map[string]any {
	t.Helper()
	doc := readYAMLMap(t, "contract/internal.spec.yaml")
	ref := pathRefs(t, doc)[path]
	if ref == "" {
		t.Fatalf("source path %q is absent", path)
	}
	resource := readYAMLMap(t, filepath.Join("contract", strings.TrimPrefix(ref, "./")))
	operation, ok := resource[strings.ToLower(method)].(map[string]any)
	if !ok {
		t.Fatalf("%s %s operation is absent", method, path)
	}
	return operation
}

func schemaComponent(t *testing.T, path, name string) map[string]any {
	t.Helper()
	doc := readYAMLMap(t, path)
	components, ok := doc["components"].(map[string]any)
	if !ok {
		t.Fatalf("%s components = %#v; want an object", path, doc["components"])
	}
	schemas, ok := components["schemas"].(map[string]any)
	if !ok {
		t.Fatalf("%s schemas = %#v; want an object", path, components["schemas"])
	}
	schema, ok := schemas[name].(map[string]any)
	if !ok {
		t.Fatalf("%s schema %s is absent", path, name)
	}
	return schema
}

// resolveContractRef turns a $ref as written inside contract/ — relative to
// the directory of the file that carries it — into a repository-relative file
// path plus the part after '#'.
func resolveContractRef(t *testing.T, fromDir, ref string) (string, string) {
	t.Helper()
	file, fragment, ok := strings.Cut(ref, "#")
	if !ok {
		t.Fatalf("ref %q carries no fragment", ref)
	}
	return filepath.Clean(filepath.Join(fromDir, file)), fragment
}

func parameterComponent(t *testing.T, path, name string) map[string]any {
	t.Helper()
	doc := readYAMLMap(t, path)
	components, ok := doc["components"].(map[string]any)
	if !ok {
		t.Fatalf("%s components = %#v; want an object", path, doc["components"])
	}
	parameters, ok := components["parameters"].(map[string]any)
	if !ok {
		t.Fatalf("%s parameters = %#v; want an object", path, components["parameters"])
	}
	parameter, ok := parameters[name].(map[string]any)
	if !ok {
		t.Fatalf("%s parameter %s is absent", path, name)
	}
	return parameter
}

func assertIntegerPaginationParameter(t *testing.T, parameter map[string]any, name string, defaultValue int) {
	t.Helper()
	if parameter["name"] != name || parameter["in"] != "query" {
		t.Fatalf("pagination parameter %s = %#v; want a query parameter", name, parameter)
	}
	schema, ok := parameter["schema"].(map[string]any)
	if !ok || schema["type"] != "integer" || schema["format"] != "int32" {
		t.Fatalf("pagination parameter %s schema = %#v; want int32", name, parameter["schema"])
	}
	if got, ok := schema["minimum"].(int); !ok || got != 1 {
		t.Fatalf("pagination parameter %s minimum = %#v; want 1", name, schema["minimum"])
	}
	if got, ok := schema["default"].(int); !ok || got != defaultValue {
		t.Fatalf("pagination parameter %s default = %#v; want %d", name, schema["default"], defaultValue)
	}
}

func stringSlice(t *testing.T, value any) []string {
	t.Helper()
	values, ok := value.([]any)
	if !ok {
		t.Fatalf("value = %#v; want a sequence", value)
	}
	result := make([]string, len(values))
	for i, value := range values {
		text, ok := value.(string)
		if !ok {
			t.Fatalf("sequence value = %#v; want a string", value)
		}
		result[i] = text
	}
	return result
}

func slicesContain(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func walkYAMLProperties(value any, visit func(string)) {
	switch value := value.(type) {
	case map[string]any:
		for key, nested := range value {
			if key == "properties" {
				if properties, ok := nested.(map[string]any); ok {
					for property := range properties {
						visit(property)
					}
				}
			}
			walkYAMLProperties(nested, visit)
		}
	case []any:
		for _, nested := range value {
			walkYAMLProperties(nested, visit)
		}
	}
}

// copyRootTask copies the repository-level version gate into a workspace at
// the path the gate resolves its own repository root from. The fixtures use
// it because the gate is a repository-level task now: it derives everything
// from the directory two levels above itself, so the copy must sit at
// <workspace>/mise-tasks/version-gate, not wherever the original lives.
func copyRootTask(t *testing.T) (string, string) {
	t.Helper()

	workspace := t.TempDir()
	source, err := filepath.Abs("../mise-tasks/version-gate")
	if err != nil {
		t.Fatalf("resolve the repository-level version gate: %v", err)
	}
	destination := filepath.Join(workspace, "mise-tasks", "version-gate")
	contents, err := os.ReadFile(source)
	if err != nil {
		t.Fatalf("read the repository-level version gate: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0o750); err != nil {
		t.Fatalf("create the version gate directory: %v", err)
	}
	if err := os.WriteFile(destination, contents, 0o750); err != nil {
		t.Fatalf("copy the repository-level version gate: %v", err)
	}

	return workspace, destination
}

func initializeRepository(t *testing.T, workspace string) {
	t.Helper()
	runGit(t, workspace, "init", "-q", "-b", "main")
}

func runGit(t *testing.T, workspace string, arguments ...string) {
	t.Helper()
	commandArguments := append([]string{"-C", workspace}, arguments...)
	command := exec.Command("git", commandArguments...)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(arguments, " "), err, output)
	}
}

func runFileTaskWithArgs(task, workspace string, arguments, environment []string) (string, error) {
	command := exec.Command(task, arguments...)
	command.Dir = workspace
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "BASELINE_REF=") {
			command.Env = append(command.Env, entry)
		}
	}
	command.Env = append(command.Env, environment...)
	output, err := command.CombinedOutput()

	return string(output), err
}

func writeExecutable(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf("create executable directory: %v", err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o750); err != nil {
		t.Fatalf("write executable %s: %v", path, err)
	}
}

func writeFile(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf("create fixture directory: %v", err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatalf("write fixture %s: %v", path, err)
	}
}

// versionGateOasdiffScript answers the verdicts and raw diff the gate reads, steered
// by OASDIFF_VERDICT (empty = changed, "breaking", "unchanged") and by
// OASDIFF_FAIL_COMMAND for the fail-closed cases.
const versionGateOasdiffScript = `#!/bin/sh
case "$1" in
  diff)
    if [ "${OASDIFF_FAIL_COMMAND:-}" = diff ]; then
      echo 'simulated diff failure' >&2
      exit 73
    fi
    if [ -n "${OASDIFF_RAW_DIFF:-}" ]; then
      printf '%s\n' "$OASDIFF_RAW_DIFF"
    else
      echo '{}'
    fi
    ;;
  changelog)
    if [ "${OASDIFF_FAIL_COMMAND:-}" = changelog ]; then
      echo 'simulated changelog failure' >&2
      exit 73
    fi
    if [ "${OASDIFF_VERDICT:-}" = unchanged ]; then
      echo '[]'
    else
      echo '[{"change":true}]'
    fi
    ;;
  breaking)
    if [ "${OASDIFF_FAIL_COMMAND:-}" = breaking ]; then
      echo 'simulated breaking failure' >&2
      exit 73
    fi
    if [ "${OASDIFF_VERDICT:-}" = breaking ]; then
      echo 'simulated valid breaking verdict'
      exit 1
    fi
    exit 0
    ;;
  *)
    exit 74
    ;;
esac
`

type versionGateOptions struct {
	// Optional fixture paths default to public.gen.yaml and contract/VERSION.
	baseSurfaceName string
	baseVersionName string
	baseVersion     string
	headVersion     string
	renumberFrom    string
}

// versionGateFixture builds a throwaway repository laid out like this
// repository itself — the gate at <repo>/mise-tasks/version-gate, the product
// nested at <repo>/signer. That nesting is load-bearing: the gate resolves
// tree-relative paths while git resolves ls-tree pathspecs against the
// working directory, and a product at the repository root is the one layout
// where a pre-fix gate cannot disagree with itself. The base commit carries
// the base surface and version; the working tree carries public.gen.yaml with
// an added path, headVersion and, optionally, the renumber escape. The fake
// oasdiff must reach the gate first on PATH — a real one reads whatever the
// fixture YAML happens to say.
func versionGateFixture(t *testing.T, options versionGateOptions) (string, string, string) {
	t.Helper()

	baseSurfaceName := options.baseSurfaceName
	if baseSurfaceName == "" {
		baseSurfaceName = "public.gen.yaml"
	}
	baseVersionName := options.baseVersionName
	if baseVersionName == "" {
		baseVersionName = "contract/VERSION"
	}

	workspace, task := copyRootTask(t)
	initializeRepository(t, workspace)
	writeFile(t, filepath.Join(workspace, "signer", baseSurfaceName), "openapi: 3.1.0\npaths: {}\n")
	writeFile(t, filepath.Join(workspace, "signer", baseVersionName), options.baseVersion+"\n")
	runGit(t, workspace, "add", "signer/"+baseSurfaceName, "signer/"+baseVersionName)
	runGit(t, workspace, "-c", "user.name=Contract Test", "-c", "user.email=contract-test@example.invalid", "commit", "-qm", "baseline")
	runGit(t, workspace, "switch", "-qc", "candidate")
	writeFile(t, filepath.Join(workspace, "signer", "public.gen.yaml"), "openapi: 3.1.0\npaths:\n  /status: {}\n")
	writeFile(t, filepath.Join(workspace, "signer", "contract", "VERSION"), options.headVersion+"\n")
	if options.renumberFrom != "" {
		writeFile(t, filepath.Join(workspace, "signer", "contract", "RENUMBERED_FROM"), options.renumberFrom+"\n")
	}

	fakeBin := filepath.Join(workspace, "bin")
	writeExecutable(t, filepath.Join(fakeBin, "oasdiff"), versionGateOasdiffScript)

	return workspace, task, fakeBin
}

func TestLegacyRolesAndActivityHeader(t *testing.T) {
	parameter := parameterComponent(t, "contract/parameters/header/signer_activity.yaml", "SignerActivity")
	if parameter["name"] != "X-Signer-Activity" || parameter["in"] != "header" || parameter["required"] != false {
		t.Fatal("activity must be optional header")
	}
	if !reflect.DeepEqual(parameter["schema"].(map[string]any)["enum"], []any{"active"}) {
		t.Fatal("only active activity allowed")
	}
}

func TestSessionFlowSchemaVariants(t *testing.T) {
	variants := map[string]string{"ActivationRequiredSessionFlow": "activation_required", "TOTPRequiredSessionFlow": "totp_required", "TOTPSetupRequiredSessionFlow": "totp_setup_required", "AuthenticatedSessionFlow": "authenticated"}
	for name, tag := range variants {
		schema := schemaComponent(t, "internal.gen.yaml", name)
		props := schema["properties"].(map[string]any)
		if !reflect.DeepEqual(props["state"].(map[string]any)["enum"], []any{tag}) {
			t.Errorf("%s tag", name)
		}
		required := map[string][]string{
			"ActivationRequiredSessionFlow": {"state", "totp_policy", "can_change_login", "activation_expires_at"},
			"TOTPRequiredSessionFlow":       {"state"},
			"TOTPSetupRequiredSessionFlow":  {"state", "totp_policy"},
			"AuthenticatedSessionFlow":      {"state", "totp_policy", "totp_enabled"},
		}[name]
		got := stringSlice(t, schema["required"])
		sort.Strings(got)
		sort.Strings(required)
		if !reflect.DeepEqual(got, required) {
			t.Errorf("%s required = %v; want %v", name, got, required)
		}
		filename := map[string]string{"ActivationRequiredSessionFlow": "activation_required_session_flow", "TOTPRequiredSessionFlow": "totp_required_session_flow", "TOTPSetupRequiredSessionFlow": "totp_setup_required_session_flow", "AuthenticatedSessionFlow": "authenticated_session_flow"}[name]
		sourceRequired := stringSlice(t, schemaComponent(t, "contract/schemas/session/"+filename+".yaml", name)["required"])
		sort.Strings(sourceRequired)
		if !reflect.DeepEqual(sourceRequired, required) {
			t.Errorf("%s source required = %v; want %v", name, sourceRequired, required)
		}
		if tag != "totp_required" && props["totp_policy"].(map[string]any)["$ref"] != "#/components/schemas/TOTPPolicy" {
			t.Errorf("%s must share full policy", name)
		}
	}
	flow := schemaComponent(t, "internal.gen.yaml", "SessionFlow")
	if len(flow["oneOf"].([]any)) != 4 {
		t.Fatal("four flow variants required")
	}
}

func TestAuthOperationsAndResponses(t *testing.T) {
	expected := map[string]string{
		"createSession": "201:SessionIssuedResponse", "getCurrentSession": "200:SessionResponse", "deleteCurrentSession": "204:",
		"verifyCurrentSessionTOTP": "200:SessionIssuedResponse", "activateCurrentSession": "200:SessionIssuedResponse", "createMeTOTPSetup": "201:TOTPSetupResponse",
		"confirmMeTOTPSetup": "200:SessionIssuedResponse", "disableMeTOTP": "204:", "changeMePassword": "204:", "listUsers": "200:ListUsersResponse",
		"getUser": "200:UserResponse", "createUser": "201:UserCredentialsIssuedResponse", "resetUserAccess": "200:UserCredentialsIssuedResponse", "deleteUser": "204:",
		"getAuthSettings": "200:AuthSettingsResponse", "updateAuthSettings": "200:AuthSettingsResponse",
	}
	for key, id := range expectedOperationIDs {
		want, ok := expected[id]
		if !ok {
			continue
		}
		method, path, _ := strings.Cut(key, " ")
		op := sourceOperation(t, method, path)
		responses := op["responses"].(map[string]any)
		code, name, _ := strings.Cut(want, ":")
		response, ok := responses[code].(map[string]any)
		if !ok {
			t.Fatalf("%s lacks %s", id, code)
		}
		if name != "" {
			schema := response["content"].(map[string]any)["application/json"].(map[string]any)["schema"].(map[string]any)
			if !strings.HasSuffix(schema["$ref"].(string), "/"+name) {
				t.Errorf("%s response = %v", id, schema)
			}
		}
		if responses["503"] == nil {
			t.Errorf("%s lacks 503", id)
		}
		if id == "confirmMeTOTPSetup" && responses["204"] == nil {
			t.Error("confirm must support 204")
		}
		if name == "SessionIssuedResponse" || name == "TOTPSetupResponse" || name == "UserCredentialsIssuedResponse" {
			headers := response["headers"].(map[string]any)
			cache := headers["Cache-Control"].(map[string]any)["schema"].(map[string]any)
			if cache["$ref"] != nil {
				cache = schemaComponent(t, "contract/schemas/auth/issuance_cache_control.yaml", "IssuanceCacheControl")
			}
			if !reflect.DeepEqual(cache["enum"], []any{"no-store"}) {
				t.Errorf("%s issuance must be no-store", id)
			}
		}
	}
}

func TestAuthRequestsRejectExtraFieldsAndSecretsStayAtIssuance(t *testing.T) {
	doc := readYAMLMap(t, "internal.gen.yaml")
	schemas := doc["components"].(map[string]any)["schemas"].(map[string]any)
	for _, name := range []string{"CreateSessionRequest", "VerifyCurrentSessionTOTPRequest", "ActivateCurrentSessionRequest", "ConfirmMeTOTPSetupRequest", "ChangeMePasswordRequest", "DisableMeTOTPRequest", "CreateUserRequest", "ResetUserAccessRequest", "DeleteUserRequest", "UpdateAuthSettingsRequest", "ActivationTOTP", "PasswordConfirmation", "TOTPConfirmation"} {
		schema := schemas[name].(map[string]any)
		if schema["additionalProperties"] != false {
			t.Errorf("%s must be closed", name)
		}
		props := schema["properties"].(map[string]any)
		for _, key := range []string{"role", "user_id", "status"} {
			if props[key] != nil {
				t.Errorf("%s accepts injected %s", name, key)
			}
		}
	}
	for _, name := range []string{"CreateUserRequest", "ResetUserAccessRequest", "DeleteUserRequest", "ChangeMePasswordRequest", "DisableMeTOTPRequest"} {
		if !slicesContain(stringSlice(t, schemas[name].(map[string]any)["required"]), "confirmation") {
			t.Errorf("%s proof required", name)
		}
	}
	if slicesContain(stringSlice(t, schemas["UpdateAuthSettingsRequest"].(map[string]any)["required"]), "confirmation") {
		t.Error("no-op policy proof optional")
	}
	for _, name := range []string{"Session", "SessionResponse", "SessionUser", "User", "UserResponse", "ListUsersResponse", "AuthSettings", "AuthSettingsResponse"} {
		walkYAMLProperties(schemas[name], func(p string) {
			if slicesContain([]string{"token", "temporary_password", "otpauth_uri", "secret", "password"}, p) {
				t.Errorf("%s leaks %s", name, p)
			}
		})
		if schemas[name].(map[string]any)["additionalProperties"] == false {
			t.Errorf("new response %s must remain open", name)
		}
	}
	password := schemas["NewPassword"].(map[string]any)
	if password["minLength"] != 8 || password["maxLength"] != 1024 {
		t.Error("new password Unicode length limits")
	}
	if schemas["TOTPCode"].(map[string]any)["pattern"] != "^[0-9]{6}$" {
		t.Error("TOTP string pattern")
	}
	sort := parameterComponent(t, "contract/parameters/query/sort.yaml", "userSort")["schema"].(map[string]any)
	if !reflect.DeepEqual(sort["enum"], []any{"created_at", "-created_at", "login", "-login"}) || sort["default"] != "-created_at" {
		t.Error("user sort boundary")
	}
}

func TestAuthErrorVocabularyAndBearerChallenges(t *testing.T) {
	codes := stringSlice(t, schemaComponent(t, "contract/schemas/common/problems/problem.yaml", "Problem")["x-codes"])
	for _, code := range []string{"auth.unauthorized", "auth.forbidden", "auth.state_conflict", "auth.policy_invalid", "auth.password_invalid", "user.login_conflict", "user.not_found", "user.state_invalid", "user.owner_protected"} {
		if !slicesContain(codes, code) {
			t.Errorf("missing %s", code)
		}
	}
	doc := readYAMLMap(t, "internal.gen.yaml")
	paths := doc["paths"].(map[string]any)
	var uniform any
	for path, pv := range paths {
		for method, ov := range pv.(map[string]any) {
			if !isHTTPMethod(strings.ToUpper(method)) {
				continue
			}
			op := ov.(map[string]any)
			responses := op["responses"].(map[string]any)
			response := responses["401"].(map[string]any)
			if uniform == nil {
				uniform = response
			} else if !reflect.DeepEqual(response, uniform) {
				t.Errorf("%s %s has nonuniform 401", method, path)
			}
		}
	}
	response := uniform.(map[string]any)
	if ref, ok := response["$ref"].(string); ok {
		parts := strings.Split(ref, "/")
		response = doc["components"].(map[string]any)["responses"].(map[string]any)[parts[len(parts)-1]].(map[string]any)
	}
	header := response["headers"].(map[string]any)["WWW-Authenticate"].(map[string]any)["schema"].(map[string]any)
	if !reflect.DeepEqual(header["enum"], []any{"Bearer"}) {
		t.Error("generic bearer challenge required")
	}
	for path := range paths {
		for _, word := range []string{"refresh", "recovery", "proof", "receipt", "qr", "invites"} {
			if strings.Contains(path, word) {
				t.Errorf("forbidden API %s", path)
			}
		}
	}
}

func TestAuditActorSchemaPrivacy(t *testing.T) {
	for _, surface := range []string{"internal.gen.yaml", "public.gen.yaml"} {
		actor := schemaComponent(t, surface, "AuditActor")
		if len(actor["oneOf"].([]any)) != 2 {
			t.Fatal("two actor variants required")
		}
		event := schemaComponent(t, surface, "AuditEvent")
		if !slicesContain(stringSlice(t, event["required"]), "actor") {
			t.Error("actor required")
		}
		for _, name := range []string{"Vault", "Transaction"} {
			if schemaComponent(t, surface, name)["properties"].(map[string]any)["actor"] != nil {
				t.Errorf("%s leaks actor", name)
			}
		}
		for _, name := range []string{"SystemAuditActor"} {
			props := schemaComponent(t, surface, name)["properties"].(map[string]any)
			if len(props) != 1 || props["kind"] == nil {
				t.Errorf("%s invents identity", name)
			}
		}
	}
}

func TestCollectionStateFilterDeclarations(t *testing.T) {
	for _, tc := range []struct {
		file, key, enum string
		max             int
	}{
		{"transactions_filter", "transactionStates", "transaction/transaction_state.yaml#/components/schemas/TransactionState", 8},
		{"vaults_filter", "vaultStates", "", 4},
		{"invitations_filter", "invitationStates", "", 6},
	} {
		p := parameterComponent(t, "contract/parameters/query/"+tc.file+".yaml", tc.key)
		if p["name"] != "state" || p["in"] != "query" || p["required"] != false || p["style"] != "form" || p["explode"] != true {
			t.Fatalf("invalid state parameter: %#v", p)
		}
		s := p["schema"].(map[string]any)
		if s["type"] != "array" || s["maxItems"] != tc.max {
			t.Fatalf("invalid state schema: %#v", s)
		}
		items := s["items"].(map[string]any)
		if tc.enum == "" {
			// The state is an open string in responses, so the filter
			// closes its own list to refuse unknown values.
			if got := stringSlice(t, items["enum"]); len(got) != tc.max {
				t.Fatalf("invalid state filter values: %#v", items)
			}
		} else if items["$ref"] != "../../schemas/"+tc.enum {
			t.Fatalf("invalid state schema: %#v", s)
		}
		for _, key := range []string{"minItems", "default", "uniqueItems"} {
			if _, ok := s[key]; ok {
				t.Fatalf("state schema declares %s", key)
			}
		}
	}
}
