# The tailnet's ACL, taken over from the retired exe stack.
#
# The first plan imports the live policy and replaces it with acl.hujson in
# the same apply: the only change is the retired stack's tags and their rules
# going away. expected-changes/import-acl.txt is the reviewed list; the step
# sheet checks first that no device still carries one of those tags.

# `tofu test` cannot import (its mock providers refuse), so the import is
# switched by adopt_live_acl: on for the real plan, off in tests/. It is a
# no-op once the ACL is in state, and can go after the first apply.
import {
  for_each = var.adopt_live_acl ? toset(["acl"]) : toset([])
  to       = tailscale_acl.this
  id       = each.value
}

locals {
  # The one rule this stack writes from a variable: the max stack's egress
  # proxies reach a single TCP port on the given addresses. An IPv6 address
  # takes brackets before the port. With no address the marker is put back, so
  # the policy is acl.hujson byte for byte.
  max_egress_marker = "// __MAX_EGRESS_RULE__"
  max_egress_destinations = [
    for address in var.max_upstream_addresses :
    strcontains(address, ":") ? "[${address}]:18021" : "${address}:18021"
  ]
  max_egress_rule = length(var.max_upstream_addresses) == 0 ? local.max_egress_marker : join("\n", [
    "{",
    "      \"action\": \"accept\",",
    "      \"src\":    [\"tag:max-egress\"],",
    "      \"proto\":  \"tcp\",",
    "      \"dst\":    ${jsonencode(local.max_egress_destinations)},",
    "    },",
  ])
}

resource "tailscale_acl" "this" {
  acl = replace(file("${path.module}/acl.hujson"), "// __MAX_EGRESS_RULE__", local.max_egress_rule)

  # State, not whatever the admin console holds, is the truth: an apply does
  # not stall on a policy edited there.
  overwrite_existing_content = true

  # A destroy would put the tailnet back on Tailscale's default policy (every
  # device reaching every other) or lock the owner out; it is refused. Moving
  # the ACL elsewhere is a `removed` block with destroy = false, as the old
  # stack did.
  lifecycle {
    prevent_destroy = true

    # Without its marker the policy file would drop the egress rule in
    # silence, whatever the variable says.
    precondition {
      condition     = length(split(local.max_egress_marker, file("${path.module}/acl.hujson"))) == 2
      error_message = "acl.hujson must hold the marker line for the max stack's egress rule exactly once."
    }
  }
}
