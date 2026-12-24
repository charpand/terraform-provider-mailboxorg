package provider

import (
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Secrets such as passwords are write-only attributes paired with a version
// attribute that is kept in state; see design/write-only-secrets.md.

// secretVersionChanged reports whether an update must send the secret. Terraform
// never stores a write-only value, so only the version can show an intended
// change. A version that is recorded for the first time, as after an import,
// does not send it. On create, send the secret whenever it is configured.
func secretVersionChanged(prior, planned types.Int64) bool {
	return !prior.IsNull() && !planned.IsNull() && !prior.Equal(planned)
}

// requireSecretVersion rejects a secret without its version, which could never
// be rotated.
func requireSecretVersion(secret types.String, version types.Int64, attribute string) diag.Diagnostics {
	var diags diag.Diagnostics
	if !secret.IsNull() && version.IsNull() {
		diags.AddAttributeError(path.Root(attribute+"_version"), "Missing secret version",
			"Set "+attribute+"_version together with "+attribute+", and change the number whenever the secret must be sent again.")
	}
	return diags
}
