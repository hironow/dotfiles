# 調査対象一覧：`fccae84d`

[削除指示と検査の対応表](2026-12-agent-rules.md)。`git ls-tree -r fccae84d` にある Markdown 236本を、AI 専用ではない README・履歴・テスト入力も含めて照合した。数字は Git blob の改行数。行範囲は原則 1–記載値。変更候補以外は現状維持。`.md` 以外の指示と除外根拠は対応表に記載。

## 入口・配布元（5件）

- `AGENTS.md` — 125
- `CLAUDE.md` — 1
- `ROOT_AGENTS.md` — 233
- `ROOT_CLAUDE.md` — 28
- `emulator/AGENTS.md` — 134

## 配布されるテーマ別ガイド（31件）

- `ROOT_AGENTS_docs_agents_bun-test-migration.md` — 75
- `ROOT_AGENTS_docs_agents_ci-speed.md` — 169
- `ROOT_AGENTS_docs_agents_cli-tools.md` — 132
- `ROOT_AGENTS_docs_agents_commit-discipline.md` — 66
- `ROOT_AGENTS_docs_agents_core-shell-ports.md` — 161
- `ROOT_AGENTS_docs_agents_dependency-policy.md` — 107
- `ROOT_AGENTS_docs_agents_docs-discipline.md` — 185
- `ROOT_AGENTS_docs_agents_draft-ci.md` — 30
- `ROOT_AGENTS_docs_agents_egm.md` — 92
- `ROOT_AGENTS_docs_agents_enforcement.md` — 84
- `ROOT_AGENTS_docs_agents_formal-methods.md` — 46
- `ROOT_AGENTS_docs_agents_frontend-ci.md` — 151
- `ROOT_AGENTS_docs_agents_gcp-cost-guardrails.md` — 94
- `ROOT_AGENTS_docs_agents_go-tooling.md` — 171
- `ROOT_AGENTS_docs_agents_headroom.md` — 21
- `ROOT_AGENTS_docs_agents_hunk-review.md` — 20
- `ROOT_AGENTS_docs_agents_iac-drift-policy.md` — 69
- `ROOT_AGENTS_docs_agents_naming.md` — 138
- `ROOT_AGENTS_docs_agents_observability.md` — 75
- `ROOT_AGENTS_docs_agents_performance.md` — 42
- `ROOT_AGENTS_docs_agents_plain-language.md` — 64
- `ROOT_AGENTS_docs_agents_plan-review.md` — 111
- `ROOT_AGENTS_docs_agents_project-structure.md` — 83
- `ROOT_AGENTS_docs_agents_python-tooling.md` — 144
- `ROOT_AGENTS_docs_agents_rtk.md` — 63
- `ROOT_AGENTS_docs_agents_rust-tooling.md` — 106
- `ROOT_AGENTS_docs_agents_semgrep.md` — 68
- `ROOT_AGENTS_docs_agents_skills-maintenance.md` — 115
- `ROOT_AGENTS_docs_agents_tdd-workflow.md` — 36
- `ROOT_AGENTS_docs_agents_testing.md` — 153
- `ROOT_AGENTS_docs_agents_web-ui.md` — 93

## プラグインの実行時指示・README（25件）

- `plugins/autodesign/README.md` — 64
- `plugins/autodesign/agents/designer.md` — 186
- `plugins/autodesign/skills/analyze-results/SKILL.md` — 31
- `plugins/autodesign/skills/design-loop/SKILL.md` — 137
- `plugins/autodesign/skills/design-loop/references/decision-logic.md` — 149
- `plugins/autodesign/skills/design/SKILL.md` — 91
- `plugins/autodesign/skills/setup-design/SKILL.md` — 189
- `plugins/autoresearch/README.md` — 53
- `plugins/autoresearch/agents/researcher.md` — 163
- `plugins/autoresearch/skills/analyze-results/SKILL.md` — 57
- `plugins/autoresearch/skills/research-loop/SKILL.md` — 100
- `plugins/autoresearch/skills/research-loop/references/decision-logic.md` — 140
- `plugins/autoresearch/skills/research/SKILL.md` — 68
- `plugins/autoresearch/skills/setup-experiment/SKILL.md` — 128
- `plugins/autoreview/README.md` — 42
- `plugins/autoreview/agents/reviewer.md` — 188
- `plugins/autoreview/skills/analyze-results/SKILL.md` — 67
- `plugins/autoreview/skills/distill-rule/SKILL.md` — 188
- `plugins/autoreview/skills/distill-rule/references/rule-templates.md` — 202
- `plugins/autoreview/skills/review-loop/SKILL.md` — 87
- `plugins/autoreview/skills/review-loop/references/decision-logic.md` — 97
- `plugins/autoreview/skills/review/SKILL.md` — 98
- `plugins/autoreview/skills/setup-review/SKILL.md` — 142
- `plugins/grilling/README.md` — 21
- `plugins/grilling/skills/grit-grill/SKILL.md` — 144

## リポジトリ専用エージェント定義（4件）

- `agents/test-generator.md` — 62
- `config/pi/agents/codex-jev-writer.md` — 16
- `config/pi/agents/codex-jev.md` — 15
- `config/pi/agents/egm-reviewer.md` — 25

## 採用先にコピーする雛形（2件）

- `templates/agent-baseline/.semgrep/README.md` — 38
- `templates/agent-baseline/README-agents-setup.md` — 91

## 決定記録・索引（削除禁止）（103件）

- `docs/adr/0001-devcontainer-debian-features.md` — 172
- `docs/adr/0002-coder-prebuilt-image.md` — 120
- `docs/adr/0003-actions-pin-sha.md` — 94
- `docs/adr/0004-workspace-tailnet-routing.md` — 134
- `docs/adr/0005-install-path-rationalization.md` — 374
- `docs/adr/0006-mise-version-pinning.md` — 270
- `docs/adr/0007-coder-server-install-hardening.md` — 155
- `docs/adr/0008-event-driven-workspace-runner.md` — 239
- `docs/adr/0009-retract-cron-trigger-from-adr-0008.md` — 146
- `docs/adr/0010-cloud-sql-postgres-for-coder.md` — 203
- `docs/adr/0011-exe-multi-project-systemd-env.md` — 193
- `docs/adr/0012-exe-actor-type-env-injection.md` — 138
- `docs/adr/0013-project-lifecycle-severity-classification.md` — 124
- `docs/adr/0014-vendor-emulator-telemetry-from-submodules.md` — 46
- `docs/adr/0015-adopt-portless-for-local-dev-urls.md` — 42
- `docs/adr/0016-integrate-emulate-api-emulators-via-npx.md` — 43
- `docs/adr/0017-retire-pnpm-global-for-corepack.md` — 123
- `docs/adr/0018-windows-native-mvp.md` — 151
- `docs/adr/0019-windows-scoop-dump-record-only.md` — 145
- `docs/adr/0020-normalize-shell-script-line-endings.md` — 121
- `docs/adr/0021-git-config-include-split.md` — 121
- `docs/adr/0022-powershell-starship-profile-init.md` — 134
- `docs/adr/0023-mise-activate-only-no-shims-path.md` — 143
- `docs/adr/0024-powershell-mise-activate-profile.md` — 128
- `docs/adr/0025-justfile-mise-tool-wrap.md` — 154
- `docs/adr/0026-antigravity-cli-instruction-layer.md` — 71
- `docs/adr/0027-bun-only-retire-per-repo-pnpm-carveout.md` — 131
- `docs/adr/0028-flatt-pypi-mirror-default-index.md` — 91
- `docs/adr/0029-claude-config-lint-gate.md` — 113
- `docs/adr/0030-per-host-dump-layout.md` — 124
- `docs/adr/0031-disable-mise-corepack-on-windows.md` — 94
- `docs/adr/0032-windows-scoop-restore-add-scoop.md` — 55
- `docs/adr/0033-windows-deploy-global-mise-install.md` — 57
- `docs/adr/0034-exe-stack-mothball-mode.md` — 112
- `docs/adr/0035-runner-disk-gc.md` — 350
- `docs/adr/0036-mise-npm-backend-bun.md` — 83
- `docs/adr/0037-layered-claude-settings-fragments.md` — 126
- `docs/adr/0038-declarative-third-party-skills.md` — 65
- `docs/adr/0039-windows-bootstrap-ps1.md` — 95
- `docs/adr/0040-npm-args-inert-under-bun.md` — 60
- `docs/adr/0041-retire-third-party-claudelint.md` — 59
- `docs/adr/0042-interactive-runner-watchdog.md` — 61
- `docs/adr/0043-self-authored-skills-through-the-skills-cli.md` — 81
- `docs/adr/0044-python-toolchain-uv-ruff-ty.md` — 65
- `docs/adr/0045-coder-control-plane-retired.md` — 106
- `docs/adr/0047-rtk-mandatory-base-tooling.md` — 145
- `docs/adr/0048-required-claude-plugins.md` — 61
- `docs/adr/0049-headroom-mandatory-base-tooling.md` — 163
- `docs/adr/0050-pin-go-sources-to-lf.md` — 117
- `docs/adr/0051-adopt-decision-queue-for-new-records.md` — 80
- `docs/adr/0052-renew-global-agent-instructions.md` — 91
- `docs/adr/0053-stop-using-flatt-mirrors.md` — 80
- `docs/adr/0054-run-portless-directly.md` — 71
- `docs/adr/0055-run-emulate-with-bunx.md` — 73
- `docs/adr/0056-common-claude-plugin-set.md` — 109
- `docs/adr/0057-shared-plugins-need-no-per-home-settings.md` — 106
- `docs/adr/0058-pi-web-search-ollama.md` — 79
- `docs/adr/0059-retire-remote-pi.md` — 68
- `docs/adr/0060-frozen-image-generation-has-one-source.md` — 84
- `docs/adr/0061-version-generator-in-go.md` — 109
- `docs/adr/0062-one-windows-ollama-for-wsl.md` — 85
- `docs/adr/0063-declared-tailnet-forward-of-ollama.md` — 84
- `docs/adr/0064-mirrored-wsl-uses-the-shared-loopback.md` — 78
- `docs/adr/0065-kernel-cve-is-evidence-only.md` — 140
- `docs/adr/0066-doctor-warns-only-what-needs-action.md` — 105
- `docs/adr/0067-use-podman-for-managed-containers.md` — 100
- `docs/adr/0068-pin-the-dev-container-mise.md` — 97
- `docs/adr/0069-type-check-and-lint-for-every-os.md` — 87
- `docs/adr/0070-no-pnpm-on-native-windows.md` — 94
- `docs/adr/0071-rust-clippy-for-every-target.md` — 84
- `docs/adr/0072-telemetry-is-upstream-otel-lgtm.md` — 94
- `docs/adr/0073-mwg-v1-before-the-plugin-cooldown.md` — 88
- `docs/adr/0074-bump-declared-agent-plugins-without-the-wait.md` — 97
- `docs/adr/0075-agent-bump-runs-on-uncommitted-declarations.md` — 87
- `docs/adr/0076-browser-ui-platform-first-then-ui-sdk.md` — 107
- `docs/adr/0077-doctor-info-for-retained-distros-and-windows-podman-cli.md` — 98
- `docs/adr/0078-frontend-ci-under-two-minutes.md` — 104
- `docs/adr/0079-dotfiles-follows-the-frontend-ci-guide.md` — 115
- `docs/adr/0080-established-terms-not-private-ones.md` — 106
- `docs/adr/0081-scheduled-tasks-start-through-run-hidden.md` — 100
- `docs/adr/0082-declare-the-antigravity-plugin.md` — 60
- `docs/adr/0083-git-hooks-run-no-whole-repository-check.md` — 96
- `docs/adr/0084-git-hooks-only-check.md` — 101
- `docs/adr/0085-slim-prek-hooks-to-check-only-guards.md` — 137
- `docs/adr/0086-pwsh-mise-block-skips-github-actions.md` — 95
- `docs/adr/0087-declared-mcp-servers-for-every-agent.md` — 98
- `docs/adr/0088-ci-speed-standard-for-every-language.md` — 115
- `docs/adr/0089-dev-container-tests-off-pull-requests.md` — 132
- `docs/adr/0090-keep-one-justfile-no-modules.md` — 69
- `docs/adr/0091-review-against-requirements-three-rounds.md` — 85
- `docs/adr/0092-generated-docs-code-as-spec-provable-glossary.md` — 100
- `docs/adr/0093-tests-check-code-not-file-text.md` — 72
- `docs/adr/0094-vendor-semgrep-guardrails.md` — 66
- `docs/adr/0095-agent-hook-unregistered-formatter.md` — 63
- `docs/adr/0096-retire-hookify-from-the-shared-plugins.md` — 61
- `docs/adr/0097-crypto-doctor-read-only-rsa-and-quantum-diagnosis.md` — 124
- `docs/adr/0098-crypto-doctor-trust-anchors-and-doctor-wiring.md` — 108
- `docs/adr/0099-pi-web-access-replaces-ollama-web-search.md` — 81
- `docs/adr/0100-glossary-checks-the-core-shell-split.md` — 119
- `docs/adr/0101-declare-the-tradingview-mcp-server.md` — 62
- `docs/adr/0102-crypto-doctor-probes-named-hosts.md` — 72
- `docs/adr/0103-use-merge-commits-for-dotfiles-pull-requests.md` — 46
- `docs/adr/README.md` — 258

## 過去の実装計画（24件）

- `docs/plan/agent-hooks-go-contracts.md` — 192
- `docs/plan/agent-hooks-go.md` — 745
- `docs/plan/agent-hooks-windows.md` — 104
- `docs/plan/bun-minimum-release-age-seconds.md` — 68
- `docs/plan/ca-control-ipv4.md` — 149
- `docs/plan/dependabot-private-submodule.md` — 93
- `docs/plan/dependabot-skip-all-submodules.md` — 80
- `docs/plan/disk-gc-job-guard.md` — 74
- `docs/plan/doctor-os-aware-warn.md` — 149
- `docs/plan/doctor-windows-wsl-warn.md` — 167
- `docs/plan/egm-integration.md` — 172
- `docs/plan/gcp-cost-guardrails-rollout.md` — 116
- `docs/plan/j-cc-resume-without-worker-hook.md` — 44
- `docs/plan/kernel-cve-evidence.md` — 260
- `docs/plan/mise-version-ssot.md` — 204
- `docs/plan/mise-versions-go.md` — 167
- `docs/plan/ollama-tailnet-forward-and-mirrored-wsl.md` — 98
- `docs/plan/playwright-cli-in-setup.md` — 97
- `docs/plan/podman-gc.md` — 201
- `docs/plan/rttm-python-tooling.md` — 44
- `docs/plan/terminal-keys.md` — 286
- `docs/plan/ty-cf-update.md` — 94
- `docs/plan/windows-headless-tasks.md` — 162
- `docs/plan/wsl-compact-sparse-acl.md` — 96

## 運用手順（12件）

- `docs/runbook/brotli-doctor.md` — 136
- `docs/runbook/ca-doctor.md` — 216
- `docs/runbook/egm.md` — 112
- `docs/runbook/emudhra.md` — 57
- `docs/runbook/gcloud.md` — 53
- `docs/runbook/jev-launchers.md` — 407
- `docs/runbook/kernel-doctor.md` — 160
- `docs/runbook/ollama-windows-wsl.md` — 174
- `docs/runbook/runner-disk-gc.md` — 156
- `docs/runbook/windows-host.md` — 161
- `docs/runbook/wsl-distro-move.md` — 108
- `docs/runbook/wsl-runner-ubuntu-upgrade.md` — 35

## ツール・サブシステム・設計資料（30件）

- `.devcontainer/README.md` — 187
- `.semgrep/README.md` — 32
- `.semgrep/rules/meta/compose-v1-filename-must-be-sentineled.md` — 30
- `README.md` — 294
- `USAGE.md` — 71
- `docs/agent-sync.md` — 254
- `docs/changelogs.md` — 4193
- `docs/cli-tools.md` — 142
- `docs/decision-queue.md` — 71
- `docs/portless-urls.md` — 69
- `docs/research/2026-11-redb-sqlite.md` — 112
- `docs/wow/01-pubsub-ai-inference-smt/README.md` — 199
- `docs/wow/02-pubsub-bigtable-subscriptions/README.md` — 158
- `docs/wow/03-bigquery-continuous-queries-stateful/README.md` — 217
- `docs/wow/04-dataflow-streaming-agents/README.md` — 190
- `docs/wow/README.md` — 98
- `docs/wow/fact-check.md` — 128
- `emulator/README.md` — 318
- `emulator/elasticsearch-cli/README.md` — 40
- `emulator/emulate/README.md` — 26
- `telemetry/README.md` — 100
- `tests/README.md` — 82
- `tofu/README.md` — 34
- `tofu/tailnet/README.md` — 63
- `tools/README.md` — 15
- `tools/agent-hooks/harnesses/README.md` — 58
- `tools/mise-versions/README.md` — 55
- `tools/rttm/README.md` — 30
- `tools/simple-server/README.md` — 27
- `tools/tmux/CHEATSHEET.md` — 91

## 外部 gitlink（内部は対象外）（32件）

- `gcloud/adk-go`
- `gcloud/adk-js`
- `gcloud/adk-python`
- `gcloud/agent-starter-pack`
- `gcloud/cloud-run-mcp`
- `gcloud/gcloud-mcp`
- `gcloud/gemini-cloud-assist-mcp`
- `gcloud/genai-toolbox`
- `gcloud/gke-mcp`
- `gcloud/google-analytics-mcp`
- `gcloud/knowledge-catalog`
- `gcloud/mcp`
- `gcloud/mcp-security`
- `payments/ACP`
- `payments/AP2`
- `payments/UCP`
- `payments/mastercard-verifiable-intent`
- `payments/visa-trusted-agent-protocol`
- `payments/x402`
- `protocols/A2A`
- `protocols/A2UI`
- `protocols/ADP`
- `protocols/AG-UI`
- `protocols/AgentSkills`
- `protocols/MCP`
- `protocols/MCP-Apps`
- `protocols/MCP-UI`
- `protocols/NLIP`
- `protocols/OpenResponses`
- `protocols/UTCP`
- `protocols/webmcp-tools`
- `tools/tmux/plugins/tmux-resurrect`
