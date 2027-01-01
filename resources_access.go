package main

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func resourceSSHKey() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").required().forceNew().skipCreate().desc("Project owning the SSH key."),
		field(kindString, "name").required().forceNew().desc("Key name."),
		field(kindString, "public_key").optional().computed().forceNew().desc("SSH public key. Omit to generate an Ed25519 keypair."),
		field(kindString, "private_key_pem").computed().sensitive().desc("Generated private key (only returned on creation)."),
		field(kindString, "fingerprint").computed().desc("Public key fingerprint."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
	}
	return newResource(resourceConfig{
		description:   "Manages a LatticeVE project SSH key.",
		attrs:         attrs,
		createPath:    pathTemplate("/api/v1/projects/{project_id}/ssh-keys"),
		createWrapper: "ssh_key",
		createExtras:  map[string]string{"private_key_pem": "private_key_pem"},
		readPath:      pathTemplate("/api/v1/projects/{project_id}/ssh-keys"),
		readWrapper:   "ssh_keys",
		deletePath:    pathTemplate("/api/v1/projects/{project_id}/ssh-keys/{id}"),
		importFields:  []string{"project_id"},
	})
}

func resourceAPIKey() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "name").required().forceNew().desc("API key name."),
		field(kindInt, "expires_in_days").optional().forceNew().validateWith(validation.IntBetween(1, 3650)).desc("Optional lifetime in days (1-3650)."),
		field(kindString, "secret").computed().sensitive().desc("API key secret. Only returned on creation."),
		field(kindString, "key_prefix").computed().desc("Visible key prefix."),
		field(kindString, "issuer").computed().desc("Token issuer."),
		field(kindString, "subject").computed().desc("Token subject."),
		field(kindString, "principal_type").computed().desc("Principal type."),
		field(kindString, "state").computed().desc("Key state."),
		field(kindString, "expires_at").computed().desc("Expiration timestamp."),
		field(kindString, "last_used_at").computed().desc("Last use timestamp."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
	}
	return newResource(resourceConfig{
		description:   "Manages a LatticeVE API key owned by the authenticated principal.",
		attrs:         attrs,
		createPath:    pathTemplate("/api/v1/api-keys"),
		createWrapper: "api_key",
		createExtras:  map[string]string{"secret": "secret"},
		readPath:      pathTemplate("/api/v1/api-keys"),
		readWrapper:   "api_keys",
		deletePath:    pathTemplate("/api/v1/api-keys/{id}"),
	})
}

func resourceOIDCProvider() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "name").required().desc("Provider name."),
		field(kindString, "display_name").optional().computed().desc("Display name."),
		field(kindString, "preset").optional().computed().validateWith(validation.StringInSlice([]string{"oidc", "keycloak", "authentik", "okta", "google", "azure"}, false)).desc("Provider preset."),
		field(kindString, "issuer").required().validateWith(validateHTTPSURL).desc("OIDC issuer URL."),
		field(kindString, "client_id").required().desc("OAuth client ID."),
		field(kindString, "client_secret").optional().sensitive().writeOnly().desc("OAuth client secret. Write-only; not stored in Terraform state. Required on create; omit on update to preserve the existing secret."),
		field(kindString, "client_secret_version").optional().notSent().desc("Arbitrary version tag; change to rotate the write-only client_secret."),
		field(kindString, "redirect_url").required().validateWith(validateRedirectURL).desc("Callback URL."),
		field(kindString, "auth_url").optional().computed().clearIfMissing().validateWith(validateHTTPSURL).desc("Authorization endpoint override."),
		field(kindString, "token_url").optional().computed().clearIfMissing().validateWith(validateHTTPSURL).desc("Token endpoint override."),
		field(kindString, "jwks_url").optional().computed().clearIfMissing().validateWith(validateHTTPSURL).desc("JWKS endpoint override."),
		field(kindSetString, "scopes").optional().computed().desc("Requested scopes."),
		field(kindBool, "enabled").optional().computed().desc("Enable this provider."),
		field(kindBool, "has_client_secret").computed().desc("Whether a client secret is stored."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Update timestamp."),
	}
	return newResource(resourceConfig{
		description: "Manages a LatticeVE SSO/OIDC provider.",
		attrs:       attrs,
		preCreate: func(_ context.Context, d *schema.ResourceData, _ *Client) error {
			secret, _ := writeOnlyString(d, "client_secret")
			if secret == "" {
				return fmt.Errorf("client_secret is required when creating an OIDC provider")
			}
			return nil
		},
		createPath:    pathTemplate("/api/v1/cluster/oidc-providers"),
		createWrapper: "oidc_provider",
		readPath:      pathTemplate("/api/v1/cluster/oidc-providers"),
		readWrapper:   "oidc_providers",
		updatePath:    pathTemplate("/api/v1/cluster/oidc-providers/{id}"),
		updateMethod:  "PATCH",
		updateFields:  []string{"name", "display_name", "preset", "issuer", "client_id", "client_secret", "redirect_url", "auth_url", "token_url", "jwks_url", "scopes", "enabled"},
		updateWrapper: "oidc_provider",
		deletePath:    pathTemplate("/api/v1/cluster/oidc-providers/{id}"),
	})
}

func resourceProjectMember() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").required().forceNew().skipCreate().desc("Project UUID."),
		field(kindString, "issuer").required().forceNew().desc("Principal issuer URI."),
		field(kindString, "subject").required().forceNew().desc("Principal subject."),
		field(kindString, "principal_type").required().forceNew().validateWith(validation.StringInSlice([]string{"user", "service"}, false)).desc("Principal type: user or service."),
		field(kindString, "role").required().validateWith(validation.StringInSlice([]string{"project_admin", "project_operator", "project_reader"}, false)).desc("Project role."),
	}
	return newResource(resourceConfig{
		description:   "Manages a LatticeVE project role assignment.",
		attrs:         attrs,
		createPath:    pathTemplate("/api/v1/projects/{project_id}/members"),
		createWrapper: "member",
		readPath:      pathTemplate("/api/v1/projects/{project_id}/members"),
		readWrapper:   "members",
		updateCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			payload, err := buildPayload(d, attrs)
			if err != nil {
				return err
			}
			_, err = client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/members", d), payload, nil)
			return err
		},
		deletePath:   pathTemplate("/api/v1/projects/{project_id}/members/{id}"),
		importFields: []string{"project_id"},
	})
}

func resourceAccountMember() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "account_id").required().forceNew().skipCreate().desc("Account UUID."),
		field(kindString, "issuer").required().forceNew().desc("Principal issuer URI."),
		field(kindString, "subject").required().forceNew().desc("Principal subject."),
		field(kindString, "principal_type").required().forceNew().validateWith(validation.StringInSlice([]string{"user", "service"}, false)).desc("Principal type: user or service."),
		field(kindString, "role").required().validateWith(validation.StringInSlice([]string{"account_admin", "account_reader"}, false)).desc("Account role."),
	}
	return newResource(resourceConfig{
		description:   "Manages a LatticeVE account role assignment.",
		attrs:         attrs,
		createPath:    pathTemplate("/api/v1/accounts/{account_id}/members"),
		createWrapper: "member",
		readPath:      pathTemplate("/api/v1/accounts/{account_id}/members"),
		readWrapper:   "members",
		updateCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			payload, err := buildPayload(d, attrs)
			if err != nil {
				return err
			}
			_, err = client.Post(ctx, resolvePath("/api/v1/accounts/{account_id}/members", d), payload, nil)
			return err
		},
		deletePath:   pathTemplate("/api/v1/accounts/{account_id}/members/{id}"),
		importFields: []string{"account_id"},
	})
}
