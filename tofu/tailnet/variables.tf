variable "tailnet" {
  description = "The tailnet's name, as the Tailscale API knows it (e.g. <user>@github or <org>.ts.net); `-` means the API key's own tailnet."
  type        = string
}

variable "adopt_live_acl" {
  description = "Import the tailnet's live ACL into this stack's state (acl.tf). Only tofu test turns it off: its mock providers cannot import."
  type        = bool
  default     = true
}

variable "max_upstream_addresses" {
  description = "The tailnet addresses (IPv4, and IPv6 if wanted) of the one host the max stack's egress proxies may reach on TCP 18021. Empty means no rule. The host is user-owned and untagged, so it is named by address, and the address stays in the gitignored tfvars because this repo is public."
  type        = list(string)
  default     = []

  validation {
    condition = alltrue([
      for address in var.max_upstream_addresses :
      can(regex("^100\\.(6[4-9]|[7-9][0-9]|1[01][0-9]|12[0-7])\\.(25[0-5]|2[0-4][0-9]|1?[0-9]?[0-9])\\.(25[0-5]|2[0-4][0-9]|1?[0-9]?[0-9])$", address))
      || (can(regex("^fd7a:115c:a1e0:[0-9a-f:]*$", address)) && can(cidrhost("${address}/128", 0)))
    ])
    error_message = "Each entry must be one tailnet address: IPv4 inside 100.64.0.0/10, or lower-case IPv6 inside fd7a:115c:a1e0::/48. No ranges and no names."
  }

  validation {
    condition     = length(distinct(var.max_upstream_addresses)) == length(var.max_upstream_addresses)
    error_message = "Each address may appear once."
  }
}

variable "max_operator_issuer" {
  description = "The OIDC issuer of the cluster whose Tailscale operator may log in to the tailnet (identity.tf), exactly as the cluster's ServiceAccount tokens name it in `iss`. Null means no identity. It names a private cluster, so it stays in the gitignored tfvars because this repo is public."
  type        = string
  default     = null

  validation {
    condition     = var.max_operator_issuer == null ? true : can(regex("^https://[^\\s/]+(/[^\\s]*[^\\s/])?$", var.max_operator_issuer))
    error_message = "The issuer must be an https:// URL with no whitespace and no trailing slash: a token's `iss` claim must equal it character for character."
  }
}

# There is no variable for the state's encryption: a passphrase is a secret, so
# it reaches OpenTofu through TF_ENCRYPTION only (main.tf), never a variable a
# plan file or the state could record.
