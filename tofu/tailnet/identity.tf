# The trust the max stack's Kubernetes operator logs in with: workload
# identity federation, so no OAuth secret exists anywhere. The operator's pod
# presents its cluster's ServiceAccount token; Tailscale checks issuer,
# subject and audience against this identity and hands back a short-lived
# token that may only carry tag:max-operator.
#
# Declared only when an issuer is given. The issuer names a private cluster,
# so it comes from the gitignored tfvars (this repo is public) and reaches the
# state, which is encrypted.

resource "tailscale_federated_identity" "max_operator" {
  count = var.max_operator_issuer == null ? 0 : 1

  description = "max stack Kubernetes operator"
  issuer      = var.max_operator_issuer
  subject     = "system:serviceaccount:tailscale:operator"

  # The audience is left to Tailscale (api.tailscale.com/<client id>): the
  # owner copies it, with the client id, into the private stack.
  scopes = ["auth_keys", "devices:core", "services"]
  tags   = ["tag:max-operator"]

  # The tag must be in the policy file before a credential can carry it.
  depends_on = [tailscale_acl.this]
}

output "max_operator_client_id" {
  description = "The federated identity's client id, for the private stack's operator (oauth.clientId). Not a secret. Empty when no issuer is given."
  value       = one(tailscale_federated_identity.max_operator[*].id)
}

output "max_operator_audience" {
  description = "The audience the operator's ServiceAccount token must carry (oauth.audience). Not a secret. Empty when no issuer is given."
  value       = one(tailscale_federated_identity.max_operator[*].audience)
}
