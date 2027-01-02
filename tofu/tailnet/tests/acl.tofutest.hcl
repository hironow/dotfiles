# What this file pins: the tailnet's policy after the Coder stack's
# retirement (Phase 7, 7.2).
#
#   - The retired stack's tags are gone: tag:exe-coder, tag:exe-workspace and
#     tag:agent, as tag owners and in every rule.
#   - Both break-glass rules stay, and so does the owner's full reach: losing
#     one is how an ACL push locks the owner out.
#   - The steiner stack's tags and its one rule stay as they were.
#   - The policy in state wins over the admin console's
#     (overwrite_existing_content), so an apply never stalls on an edit made
#     there.
#
# prevent_destroy and the import block are not visible to a tofu test;
# tests/unit/test_tailnet_stack.py reads them from the files.
#
# command = plan + mock_provider: offline, no credentials, nothing created.

mock_provider "tailscale" {}

variables {
  # tofu test's mock providers cannot import (acl.tf).
  adopt_live_acl = false
  tailnet        = "zz-synthetic.example"
  state_kms_key  = "projects/zz-synthetic-project/locations/asia-northeast1/keyRings/exe-state/cryptoKeys/tailnet-state"
}

run "the_retired_stacks_tags_are_gone" {
  command = plan

  assert {
    condition     = !strcontains(tailscale_acl.this.acl, "tag:exe-coder")
    error_message = "tag:exe-coder belonged to the retired Coder control-plane VM; nothing may still issue or reach it."
  }

  assert {
    condition     = !strcontains(tailscale_acl.this.acl, "tag:exe-workspace")
    error_message = "tag:exe-workspace belonged to the retired Coder workspace VMs."
  }

  assert {
    condition     = !strcontains(tailscale_acl.this.acl, "tag:agent")
    error_message = "tag:agent belonged to AI agents inside Coder workspaces; exe's tasks on google/ax never join the tailnet."
  }
}

run "the_owner_keeps_every_way_in" {
  command = plan

  assert {
    condition     = strcontains(tailscale_acl.this.acl, "\"src\":    [\"autogroup:admin\"],\n      \"dst\":    [\"*:*\"]")
    error_message = "break-glass #1 (the tailnet's admins reach everything) must stay: without it an ACL push can lock the owner out."
  }

  assert {
    condition     = strcontains(tailscale_acl.this.acl, "\"src\":    [\"group:owners\"],\n      \"dst\":    [\"*:*\"]") && strcontains(tailscale_acl.this.acl, "\"group:owners\": [\"hironow365@gmail.com\"]")
    error_message = "break-glass #2 (the owner's email reaches everything) must stay, with the owner in group:owners."
  }

  assert {
    condition     = strcontains(tailscale_acl.this.acl, "\"src\":    [\"tag:owner\"],\n      \"dst\":    [\"*:*\"]")
    error_message = "the owner's own devices (tag:owner) must keep reaching everything."
  }
}

run "the_other_stacks_tags_are_untouched" {
  command = plan

  assert {
    condition     = strcontains(tailscale_acl.this.acl, "\"tag:steiner\":          [\"autogroup:admin\"]") && strcontains(tailscale_acl.this.acl, "\"tag:steiner-upstream\": [\"autogroup:admin\"]")
    error_message = "the steiner stack mints keys for tag:steiner and reads from tag:steiner-upstream; both tag owners must stay."
  }

  assert {
    condition     = strcontains(tailscale_acl.this.acl, "\"src\":    [\"tag:steiner\"],\n      \"dst\":    [\"tag:steiner-upstream:8080\"]")
    error_message = "the steiner workload's one rule (its upstream's port 8080, nothing else) must stay as it was."
  }
}

run "the_max_stacks_tags_exist_and_reach_nothing_by_default" {
  command = plan

  assert {
    condition     = strcontains(tailscale_acl.this.acl, "\"tag:max-operator\":     [\"autogroup:admin\"]") && strcontains(tailscale_acl.this.acl, "\"tag:max-egress\":       [\"tag:max-operator\"]")
    error_message = "the max stack's operator carries tag:max-operator (issued by admins) and issues tag:max-egress to the proxies it creates."
  }

  assert {
    condition     = !strcontains(tailscale_acl.this.acl, "tag:max-upstream")
    error_message = "the host the proxies read is a shared, user-owned machine: tagging it would remove its user identity, so no tag stands for it."
  }

  assert {
    condition     = !strcontains(tailscale_acl.this.acl, "\"src\":    [\"tag:max-egress\"]") && !strcontains(tailscale_acl.this.acl, "\"src\":    [\"tag:max-operator\"]")
    error_message = "with no upstream address given, neither max tag is the source of any rule: default deny covers them."
  }

  assert {
    condition     = tailscale_acl.this.acl == file("./acl.hujson")
    error_message = "with no upstream address given, the policy is acl.hujson byte for byte."
  }
}

run "the_max_stacks_egress_reaches_one_tcp_port_on_the_given_addresses" {
  command = plan

  variables {
    max_upstream_addresses = ["100.100.0.7", "fd7a:115c:a1e0::7"]
  }

  assert {
    condition     = strcontains(tailscale_acl.this.acl, "\"src\":    [\"tag:max-egress\"],\n      \"proto\":  \"tcp\",\n      \"dst\":    [\"100.100.0.7:18021\",\"[fd7a:115c:a1e0::7]:18021\"],")
    error_message = "the max stack's egress proxies reach TCP port 18021 on the given addresses and nothing else."
  }

  assert {
    condition     = length(split("tag:max-egress\"]", tailscale_acl.this.acl)) == 2
    error_message = "tag:max-egress is the source of exactly one rule."
  }

  assert {
    condition     = !strcontains(tailscale_acl.this.acl, "__MAX_EGRESS_RULE__")
    error_message = "the marker is replaced by the rule, not left beside it."
  }

  assert {
    condition     = !strcontains(tailscale_acl.this.acl, "\"src\":    [\"tag:max-operator\"]")
    error_message = "the max stack's operator needs no reach on the tailnet: it only talks to Tailscale's control plane."
  }

  assert {
    condition     = strcontains(tailscale_acl.this.acl, "\"src\":    [\"autogroup:admin\"],\n      \"dst\":    [\"*:*\"]") && strcontains(tailscale_acl.this.acl, "\"src\":    [\"group:owners\"],\n      \"dst\":    [\"*:*\"]") && strcontains(tailscale_acl.this.acl, "\"src\":    [\"tag:steiner\"],\n      \"dst\":    [\"tag:steiner-upstream:8080\"]")
    error_message = "adding the egress rule leaves both break-glass rules and the steiner rule as they were."
  }
}

run "an_upstream_outside_the_tailnets_ranges_is_refused" {
  command = plan

  variables {
    max_upstream_addresses = ["192.0.2.7"]
  }

  expect_failures = [var.max_upstream_addresses]
}

run "an_upstream_range_is_refused" {
  command = plan

  variables {
    max_upstream_addresses = ["100.100.0.0/24"]
  }

  expect_failures = [var.max_upstream_addresses]
}

run "an_upstream_name_is_refused" {
  command = plan

  variables {
    max_upstream_addresses = ["zz-synthetic.example"]
  }

  expect_failures = [var.max_upstream_addresses]
}

run "a_repeated_upstream_is_refused" {
  command = plan

  variables {
    max_upstream_addresses = ["100.100.0.7", "100.100.0.7"]
  }

  expect_failures = [var.max_upstream_addresses]
}

run "the_policy_in_state_wins_over_the_console" {
  command = plan

  assert {
    condition     = tailscale_acl.this.overwrite_existing_content == true
    error_message = "overwrite_existing_content must be true, or an apply stalls on any edit made in the admin console."
  }
}

run "the_member_calls_only_the_army_on_its_two_tcp_ports" {
  command = plan

  # Decode the planned policy without its line comments and trailing commas.
  assert {
    condition = alltrue([for policy in [jsondecode(replace(
      replace(tailscale_acl.this.acl, "/(?m)^\\s*//[^\n]*$/", ""),
      "/,\\s*([}\\]])/", "$1"
      ))] : (
      policy.tagOwners["tag:army"] == ["autogroup:admin"] &&
      policy.tagOwners["tag:army-member"] == ["autogroup:admin"] &&
      length(try(policy.grants, [])) == 0 &&
      [for rule in policy.acls : rule if contains(rule.src, "tag:army-member")] == [{
        action = "accept"
        src    = ["tag:army-member"]
        proto  = "tcp"
        dst    = ["tag:army:7100,7101"]
      }] &&
      [for rule in policy.acls : rule.src] == [
        ["autogroup:admin"], ["group:owners"], ["tag:owner"],
        ["tag:steiner"], ["tag:army-member"],
      ]
    )])
    error_message = "Only admins assign these tags. The army calls nobody and its member reaches only the two TCP ports."
  }
}

run "a_configured_upstream_adds_only_the_egress_source" {
  command = plan

  variables {
    max_upstream_addresses = ["100.100.0.7"]
  }

  assert {
    condition = alltrue([for policy in [jsondecode(replace(
      replace(tailscale_acl.this.acl, "/(?m)^\\s*//[^\n]*$/", ""),
      "/,\\s*([}\\]])/", "$1"
      ))] : (
      length(try(policy.grants, [])) == 0 &&
      [for rule in policy.acls : rule.src] == [
        ["autogroup:admin"], ["group:owners"], ["tag:owner"],
        ["tag:steiner"], ["tag:army-member"], ["tag:max-egress"],
      ]
    )])
    error_message = "The egress rule must not grant access to other sources."
  }
}
