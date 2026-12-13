# What this file pins: the trust the max stack's Kubernetes operator logs in
# with (identity.tf).
#
#   - With no issuer given, nothing is declared and the outputs are empty.
#   - With an issuer, exactly one federated identity: only the operator's
#     ServiceAccount of that issuer may use it, it grants tag:max-operator and
#     nothing wider, and its scopes are the three the operator needs.
#   - An issuer that could not equal a token's `iss` claim is refused at plan
#     time, not left to fail at login.
#
# command = plan + mock_provider: offline, no credentials, nothing created.

mock_provider "tailscale" {}

variables {
  # tofu test's mock providers cannot import (acl.tf).
  adopt_live_acl = false
  tailnet        = "zz-synthetic.example"
}

run "no_issuer_declares_no_identity" {
  command = plan

  assert {
    condition     = length(tailscale_federated_identity.max_operator) == 0
    error_message = "with no issuer given, the stack declares no federated identity."
  }

  assert {
    condition     = output.max_operator_client_id == null && output.max_operator_audience == null
    error_message = "with no identity, both outputs are empty."
  }
}

run "the_operator_alone_may_use_the_identity" {
  command = plan

  variables {
    max_operator_issuer = "https://issuer.zz-synthetic.example/v1/projects/zz-synthetic/locations/zz-east1/clusters/zz"
  }

  assert {
    condition     = length(tailscale_federated_identity.max_operator) == 1
    error_message = "one issuer gives exactly one federated identity."
  }

  assert {
    condition     = tailscale_federated_identity.max_operator[0].issuer == "https://issuer.zz-synthetic.example/v1/projects/zz-synthetic/locations/zz-east1/clusters/zz"
    error_message = "the identity trusts the given issuer, character for character: a token's `iss` claim must equal it."
  }

  assert {
    condition     = tailscale_federated_identity.max_operator[0].subject == "system:serviceaccount:tailscale:operator"
    error_message = "only the operator's own ServiceAccount may use the identity: no wildcard, no other namespace."
  }

  assert {
    condition     = tailscale_federated_identity.max_operator[0].tags == toset(["tag:max-operator"])
    error_message = "the identity grants tag:max-operator and nothing else; the proxies' tag is issued by that tag's owner rule."
  }

  assert {
    condition     = tailscale_federated_identity.max_operator[0].scopes == toset(["auth_keys", "devices:core", "services"])
    error_message = "the operator needs auth keys, devices and services, and no other scope (not the policy file, not other credentials)."
  }

  assert {
    condition     = length(coalesce(tailscale_federated_identity.max_operator[0].custom_claim_rules, {})) == 0
    error_message = "issuer, subject and the generated audience are the whole match; no extra claim rule is declared."
  }
}

run "a_plain_http_issuer_is_refused" {
  command = plan

  variables {
    max_operator_issuer = "http://issuer.zz-synthetic.example/v1/clusters/zz"
  }

  expect_failures = [var.max_operator_issuer]
}

run "an_issuer_with_a_trailing_slash_is_refused" {
  command = plan

  variables {
    max_operator_issuer = "https://issuer.zz-synthetic.example/v1/clusters/zz/"
  }

  expect_failures = [var.max_operator_issuer]
}

run "an_issuer_with_whitespace_is_refused" {
  command = plan

  variables {
    max_operator_issuer = "https://issuer.zz-synthetic.example/v1/clusters/zz "
  }

  expect_failures = [var.max_operator_issuer]
}
