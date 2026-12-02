package signer

import (
	"context"
	"testing"

	"github.com/vilna-io/vks-openapi/signer/oas"
)

type contractSecurity struct{}

func (contractSecurity) HandleAuth(ctx context.Context, _ oas.OperationName, _ oas.Auth) (context.Context, error) {
	return ctx, nil
}

var _ oas.SecurityHandler = contractSecurity{}
var _ oas.ConfirmMeTOTPSetupRes = (*oas.SessionIssuedResponseHeaders)(nil)
var _ oas.ConfirmMeTOTPSetupRes = (*oas.ConfirmMeTOTPSetupNoContent)(nil)

func TestGeneratedAuthBoundaryConstructsServer(t *testing.T) {
	if _, err := oas.NewServer(oas.UnimplementedHandler{}, contractSecurity{}); err != nil {
		t.Fatal(err)
	}
}
