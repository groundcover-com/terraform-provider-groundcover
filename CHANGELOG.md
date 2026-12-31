## 1.29.0

* `groundcover_secret` now accepts the `llm-provider` type, for the API key of an LLM provider that groundcover's AI features use. Data integrations can't use a secret of this type. If you manage such a key as `api_key`, change its `type` to `llm-provider`; the secret is updated in place and keeps its ID.
* `groundcover_dataintegration`: new optional `credentials` and `credentials_version` attributes. `credentials` takes the passwords, tokens and keys of an integration by their path in `config`, for example `{ "authentication.basicAuth.password" = var.db_password }`. It is write-only, so the values are never stored in Terraform state or plan. Change `credentials_version` to send new values. An integration no longer needs a `groundcover_secret` for its password, and configurations that use one keep working.
  * Requires Terraform 1.11 or later. Can't be used with `cluster`: use a `secretRef::k8s` reference in `config` there.
* `groundcover_dataintegration`: a password written directly in `config` no longer fails with `Provider produced inconsistent result after apply` when groundcover stores it as a secret and returns a reference to it. The password is still in Terraform state as plain text, so prefer `credentials`.
* Security updates for Go and dependencies.

## 1.28.0

* `groundcover_policy` now supports `monitors`, `dbm` and `cloud_cost` under `data_scope.advanced`. Cloud Cost access is all or nothing.
* The provider now rejects API redirects that change the scheme, host, or port. If your API redirects HTTP to HTTPS, set `api_url` or `GROUNDCOVER_API_URL` to the HTTPS URL directly.

## 1.27.1

* Fixed `groundcover_monitor_v2` and `groundcover_monitor_v2_json` failing `terraform validate` with `Value Conversion Error` when a dynamic `reducer` or `threshold` block has a `for_each` that is not known yet, such as one that comes from a variable. The monitor is now checked during plan, when the blocks are known

## 1.27.0

* `groundcover_policy` now accepts the `no_access` role. It grants no features by default. Use `feature_permissions` to grant individual features.

## 1.26.0

* `groundcover_ingestionkey`: new optional `cluster` and `env` attributes limit a key's remote configuration to one cluster and env. A sensor that uses the key for another cluster or env is refused. `env = ""` limits the key to clusters installed without an env, while omitting `env` allows every env. Both require remote configuration. Changing either replaces the key, and the new key has a new value, so the sensors that use it must be redeployed with it. To switch them over without a gap, add a second key with the new scope, roll it out to the sensors, check that they report, and only then remove the old key.
  * Requires a groundcover backend with scoped ingestion keys. An older backend creates the key without its scope; the provider then deletes it and fails the apply.
  * Replacing a key under the same name needs a backend whose key delete waits for Kong to drop the key. On an older in-cloud backend, the re-create right after the delete fails with a 500 or 409.
* Updated `github.com/groundcover-com/groundcover-sdk-go` to `v1.689.0` for the ingestion key's `cluster` and `env` fields

## 1.25.3

* `groundcover_monitor_v2` and `groundcover_monitor_v2_json`: `query.data_type` now accepts `issues`.

## 1.25.2

* Added `data_scope.advanced.rum` to `groundcover_policy` to filter or disable Real User Monitoring (RUM) data independently of other signals.
* `groundcover_monitor`, `groundcover_monitor_v2` and `groundcover_monitor_v2_json`: reading a monitor with an empty ID now reports it as not found without calling the API. Since 1.25.1 this failed with a 400, so Crossplane could not create monitors.
* `groundcover_dashboard`: reading a dashboard with an empty ID now reports it as not found without calling the API. Before, the read failed with an unmarshal error, so Crossplane could not create dashboards.

## 1.25.1

* `groundcover_monitor`, `groundcover_monitor_v2` and `groundcover_monitor_v2_json`: new read-only `is_provisioned` attribute. Monitors that groundcover doesn't mark as Terraform-managed (adopted with `terraform import`, edited in the UI, or created by Terraform before May 2026) now plan an in-place update that sets it, so they get the Terraform icon and lock on the next apply.
  * On-prem: upgrade your groundcover router to 1.13.405 or later before moving to this version. With an older router, the update succeeds but doesn't set the flag, so the same diff comes back on every plan.

## 1.25.0

* Added `sensitive_access` to `groundcover_policy` to manage access to log attributes marked with `sensitive()`.
* Added `feature_permissions` to `groundcover_policy`. Existing configurations preserve overrides set outside Terraform.

## 1.24.4

* The PostgreSQL monitoring example of `groundcover_dataintegration` now ignores the cloud providers' internal databases too: `ignoreDatabases` lists `azure_maintenance`, `cloudsqladmin`, `alloydbadmin` and `alloydbmetadata` beside `template0`, `template1` and `rdsadmin`
* `groundcover_monitor_v2`: `query.data_type` now accepts `ingestion`, `aws_cur` and `dbm_measurements_statement`.
* `groundcover_monitor_v2`: `query.evaluation_delay` is no longer capped at `1h`; the backend enforces the upper bound and requires exactly `48h` for `aws_cur`.
* `groundcover_monitor` and `groundcover_monitor_v2`: updates now mark the monitor as Terraform-managed, so monitors adopted with `terraform import` get the Terraform icon and lock in the UI after their first apply.

## 1.24.3

* Fixed `groundcover_apikey` failing the apply and dropping the key from state when `expiration_date` is set to a future time.
* Fixed `groundcover_apikey` failing the apply with an inconsistent result when `description` is omitted.

## 1.24.2

* Fixed `groundcover_serviceaccount` reporting a successful deletion and dropping the account from state when active API keys block deletion.

## 1.24.1

* Added a MySQL monitoring example to `groundcover_dataintegration`.

## 1.24.0

* Added `disable_renotification` to `groundcover_notification_route` `notification_settings`
* If you disabled renotification in the UI, you'll see a diff after upgrading. Add `disable_renotification = true` to keep it off

## 1.23.1

* Closed Terraform drift on configured empty values. `""`, `[]`, `{}` and an omitted `body.type` now read back as configured, so `plan` is clean after `apply`:
  * `groundcover_monitor_v2`: `team`, `category`, `labels`, `annotations`, `routing`, `display.*` (previously the apply failed with an inconsistent result)
  * `groundcover_metricspipeline`: `keep_regex`, `drop_regex`, `remove_label`, `add_label`, `raw`
  * `groundcover_synthetic_test`: `labels`, `body.type`, and `assertion` `target`/`property` set to `""` (such as `target = ""` on `exists`). Through the crossplane provider this drift was an update every ~2 seconds that also reset the synthetic's monitor alert state
* Fixed `groundcover_monitor_v2` failing `terraform validate` when `query.rollup.time`, `query.rollup.function` or `query.data_type` is only known at apply time, such as `time = each.value` under `for_each`. Validation now skips unknown values instead of reporting them as missing (#144)

## 1.23.0

* Added `create_monitor` to `groundcover_synthetic_test`. Set it to `false` to create the test without a monitor
* Upgrade note: tests whose monitor was deleted outside Terraform show a `false -> true` diff and get the monitor back on apply; add `create_monitor = false` to keep it off

## 1.22.7

* Added `notification_settings.hide_preview_graph` to `groundcover_monitor_v2` and `groundcover_monitor_v2_json`. When `true`, notifications for the monitor omit the preview graph (only Slack notifications show one today), matching the option in the monitor UI. It applies to every notification method
* Upgrade note: `hide_preview_graph` defaults to `false`. Monitors with the graph hidden in the UI show a `true -> false` diff after upgrading; add `hide_preview_graph = true` to keep it

## 1.22.6

* Documented the accepted values and defaults for `execution_error_state` and `no_data_state` on `groundcover_monitor_v2` and `groundcover_monitor_v2_json`, with examples for each option

## 1.22.5

* Expanded the `groundcover_dataintegration` documentation with supported `type` values, secret reference forms, replacement rules and common `config` keys
* Documented additional Azure, CloudWatch and Redis Cloud `config` keys
* Added `confluentscrape` and Azure resource-type examples
* Fixed the `clickhousedbm` and `postgresqldbm` examples to set `cluster` when the password is a `secretRef::k8s::` reference
* Fixed `groundcover_recurring_silence` rejecting valid non-UTC timezones such as `America/New_York`

## 1.22.4

* Updated the `groundcover_dataintegration` PostgreSQL and ClickHouse database-monitoring examples with built-in health metrics and query-statistics collection. Custom metric queries remain supported but are intentionally no longer shown in these Phase 1 examples.
* `groundcover_monitor_v2` and `groundcover_monitor_v2_json` now warn at plan time when more than one `threshold` block is configured. A monitor evaluates a single threshold, so only the first block takes effect and the rest are ignored; a future major version will reject them. The schema description and docs said "at least one threshold block", which read as multi-threshold support
* Fixed an incorrect comment in the `groundcover_dataintegration` example: the ClickHouse and PostgreSQL (`clickhousedbm` / `postgresqldbm`) password examples use a `secretRef::k8s::` reference, which points at an existing Kubernetes secret in the cluster running the integration, but the comment told users to create it with the `groundcover_secret` resource. `groundcover_secret` produces a `secretRef::store::<id>` reference, not a `secretRef::k8s::` one

## 1.22.3

* Fixed normalization of day/week relative time ranges in `groundcover_monitor_v2` and `groundcover_monitor_v2_json`.
* Fixed `groundcover_dashboard` failing `terraform apply` when `description` is omitted

## 1.22.2

* Add documentation for the consolidated aws data integration
* Fixed YAML drift on `groundcover_logspipeline` and `groundcover_tracespipeline` — formatting-only differences no longer plan a change
* `groundcover_logspipeline` and `groundcover_tracespipeline` no longer issue a redundant `GET` on every `terraform plan`
* Documented the full list of supported `data_type` values for `groundcover_storage_management_policy` — `logs`, `traces`, `events`, `monitor_instance`, and `measurements`, and documented what datatypes support `cold_move_duration`.

## 1.22.1

* Removed the inCloud-only wording from the `groundcover_storage_management_policy` documentation (resource description, docs, and README)

## 1.22.0

* Added `groundcover_storage_management_policy` — manages the per-data-type storage retention policy (default retention, cold-storage move duration, and ordered custom rules) on groundcover inCloud backends. Policies are seeded by groundcover and can be updated and imported but not created or deleted — destroying the resource only removes it from Terraform state; the policy version is managed by the backend
* Add `awscur` example to `groundcover_dataintegration`

## 1.21.0

* `groundcover_policy` now accepts an empty `data_scope = {}` block, treating it the same as omitting `data_scope` entirely — no data restrictions (access to all data). Previously the provider rejected it with "data_scope must have either 'simple' or 'advanced' specified", forcing tools that always emit the block (e.g. the Crossplane provider) to send an empty `simple` group as a workaround
* Added `tags` to `groundcover_dashboard` — an optional list of free-text strings for organizing dashboards. Sent on create/update and read back during refresh and import. Tag order and casing are preserved by the backend (it only trims surrounding whitespace and drops exact duplicates), so a supplied list round-trips without drift; leaving the attribute unset keeps the dashboard untagged
* Documented the `groundcover_dashboard` preset structure — top-level fields, layout grid, widget/query fields, and the supported `visualizationConfig.type` values
* Fixed the `groundcover_dashboard` example, which failed `terraform apply` with `Dashboard validation failed` — unsupported `gauge` visualization type (now `stat`), `editorMode = "code"` rejected by the create validator (now `builder`), a rejected `visualizationConfig.config` block (removed), and a missing `description` that caused an inconsistent-result-after-apply error

## 1.20.0

* Fixed monitor pause handling: setting `is_paused = false` now unpauses, and omitting `is_paused` preserves the monitor's current pause state instead of resetting it
* Updated groundcover SDK to v1.364.0
* Added `params` to `groundcover_notification_route` route connected apps — optional per-app delivery parameters: `channels` (list of `{ id, name }` Slack channel objects) for `slack-app` routes, and the Linear fields `team_id`, `assignee_id`, `delegate_id`, `project_id`, `resolved_status_id`, `label_ids`, and `auto_resolve`. Previously connected apps only accepted `id` and `type`, so `slack-app` and `linear` notification routes could not be managed with Terraform

## 1.19.0

* Added `query.evaluation_delay` to `groundcover_monitor_v2` and `groundcover_monitor_v2_json` — an optional evaluation delay expressed as a duration from `0s` to `1h` (e.g. `15m`, `900s`; whole seconds only, the backend limit is 3600 seconds) that delays query evaluation to account for late-arriving data. Sent on create/update and read back during refresh and import
* Documented the `connected_app_params` Linear delivery options so they show up in the Crossplane provider

## 1.18.0

* Added `groundcover_recurring_silence` — silences that repeat daily, weekly, or monthly, with per-day timeframes and a timezone
* Updated groundcover SDK to v1.345.0
* Added Linear delivery options to monitor `connected_app_params`: team, assignee, delegate, project, resolved status, labels, and auto-resolve
* Added `groundcover_skill` for managing organizational Agent Skills, including import and drift reconciliation. Managing Skills requires an admin service account
* Fixed perpetual plan diffs on monitor resources when using `w` (week) duration units like `1w`, which now round-trip cleanly instead of drifting against the backend's canonical hours. Duration normalization for `groundcover_monitor` is now scoped to the actual duration fields, so other fields (e.g. a title or description containing "1w") are no longer rewritten

## 1.17.1

* Fixed `groundcover_synthetic_test` sending `GET /api/synthetics/v1/rules/{id}` with an empty ID — the provider now treats it as not-found instead of matching `GET /api/synthetics/v1/rules/` (which redirects to the list and returns 200)

## 1.17.0

* Added `groundcover_monitor_v2_json` — a variant of `groundcover_monitor_v2` whose `notification_settings.connected_app_params` is a JSON string (`jsonencode({...})`) instead of an HCL nested map. Schema, behaviour, and the underlying API are otherwise identical; the JSON-string form is for configs generated/consumed by tooling that can't model nested maps (e.g. the Crossplane provider). The existing `groundcover_monitor_v2` is unchanged
* Fixed `groundcover_monitor_v2`/`groundcover_monitor_v2_json` connected-app delivery: `notification_settings.connected_app_params.channels` was sent to the API as bare strings, but the backend expects Slack channel objects, so channel delivery was silently broken. Channels are now objects with a required `id` and optional `name`. **Breaking:** existing configs must change `channels = ["C123"]` to `channels = [{ id = "C123" }]` (typed) / the equivalent JSON `{"id":"C123"}` shape (JSON variant). Updated `github.com/groundcover-com/groundcover-sdk-go` to `v1.320.0` for the corrected `ConnectedAppChannel` model

## 1.16.2

* Deprecated `groundcover_monitor` — the resource now emits a deprecation warning directing users to `groundcover_monitor_v2`, which provides a typed Terraform schema in place of the raw YAML blob. The resource continues to work for backward compatibility
* Refreshed the `groundcover_monitor` example to a K8s Pod Crashed monitor using GCQL
* Removed `entities`, `rum`, and `issues` from the supported `groundcover_monitor_v2` GCQL `data_type` values — only `logs`, `traces`, `events`, and `apm` are supported. These values were not actually backed by the monitors API; configs using them are now rejected at plan time with a clear validation error

## 1.16.1

* Added `pkg/tfprovider`, a public re-export of the plugin-framework provider constructor (`internal/provider.New`), so the groundcover Crossplane provider can hand the live provider to upjet for schema introspection during code generation. No change to provider behaviour.

## 1.16.0

* Added `groundcover_connected_app_json` — a variant of `groundcover_connected_app` whose `data` is a JSON string (`jsonencode({...})`) instead of a dynamic object. Behaviour, drift detection (`data_hash`), and the underlying API are identical; the JSON-string form is for configs generated/consumed by tooling that can't model dynamic objects (e.g. the Crossplane provider). The existing `groundcover_connected_app` is unchanged.

## 1.15.0

* Added `apm` as a supported GCQL `data_type` for `groundcover_monitor_v2`

## 1.14.1

* Fixed `groundcover_monitor_v2` import/update failures caused by sending the reserved `_gc_monitor_v2_query_type` annotation back to the monitors API
* Added computed `data_hash` attribute to `groundcover_connected_app` — exposes the SHA-256 hash groundcover computes over the stored (pre-redaction) data, so Terraform can detect changes to the sensitive, redacted `data` without retrieving the secret
* `groundcover_connected_app` now corrects out-of-band drift: when the API-reported `data_hash` differs from the value recorded in state, the next plan shows a diff and apply restores the configured `data`. Detection is forward-looking — it covers changes made after the baseline hash is first recorded in state (on the first refresh after upgrading to this version); resources created by an older provider adopt the current server hash as their baseline, so pre-upgrade out-of-band changes are not retroactively flagged
* Updated `github.com/groundcover-com/groundcover-sdk-go` to `v1.291.0` (adds `data_hash` to connected-app responses)

## 1.14.0

* Fixed `groundcover_synthetic_test` stability issues when Terraform/OpenTofu produces unknown values for `assertion` blocks, including module patterns using `dynamic`, `for_each`, or `optional()` values
* Fixed perpetual diffs for `groundcover_synthetic_test.http_check.headers` when users explicitly configure an empty map (`headers = {}`)
* Added `groundcover_monitor_v2`, a typed monitor resource that replaces the raw YAML blob with Terraform schema fields and supports GCQL, MetricsQL, raw SQL, custom resolve thresholds, and connected-app delivery params
* Updated `github.com/groundcover-com/groundcover-sdk-go` to `v1.287.0` so monitor resources use the current generated monitor model; `isProvisioned` is now sent on monitor create requests per the current SDK shape

## 1.13.4

* Documented that `groundcover_policy` import takes the policy **UUID** (not the name) — the import example and generated docs now show a UUID placeholder and point at the UI/network tab for finding it
* Documented the allowed keys in the `groundcover_policy` `role` map (`read`, `write`, `admin`) in the schema description so they appear in the generated docs; the value is unused on the backend
* Added schema validation for the `groundcover_policy` `role` map — the provider now rejects invalid keys (`read`, `write`, and `admin` are the only accepted values) at plan time with a clear error, rather than propagating an opaque 400 from the backend

## 1.13.3

* Fixed wrong parsing of time duration in monitors (1d and complex formats like 1h30m)

## 1.13.2

* Documented that managing `groundcover_secret` resources (create, update, delete) requires a service account with the **admin** role — clarifies the permission requirement that previously surfaced only as an API error

## 1.13.1

* Documentation fix for `Monitor` resource examples

## 1.13.0

* Added `groundcover_metricspipeline` resource for configuring metrics relabeling rules (keep/drop metrics by regex, add labels, raw VictoriaMetrics relabel rules)
* Updated groundcover SDK from v1.244.0 to v1.256.0
* Added Terraform provisioning metadata to `groundcover_monitor` create and update requests — monitor resources now always send `isProvisioned: true`, matching dashboard behavior

## 1.12.2

* Updated `groundcover_synthetic_test` assertion `source` field — SSL/TLS properties (`certificateValid`, `certificateExpiresIn`, `tlsVersion`, `chainValid`, `cipherSuite`) and TCP properties (`tcpConnection`, `responseContains`) can now be used directly as `source` values instead of requiring `source = "ssl"/"tcp"` with a separate `property` field
* Added config validation that rejects `property` when using a property-as-source value (e.g., `source = "certificateValid"` with `property` set)
* Updated docs and examples to use the new direct-source syntax; the old `source + property` syntax remains fully backwards compatible

## 1.12.1

* Fixed DNS assertion source — fixed from `dns` to `dnsAnswer` to match the backend API

## 1.12.0

* Improved `property` field documentation for `groundcover_synthetic_test` assertions — added per-source usage details and HCL examples for SSL properties (`certificateValid`, `certificateExpiresIn`, `chainValid`)
* Added DNS check support to `groundcover_synthetic_test` resource — supports `domain`, `record_type`, `port`, `resolver`, `dnssec`, and `timeout` configuration for DNS resolution monitoring
* Added DNS assertion source (`dns`) for DNS check assertions
* Added TCP check support to `groundcover_synthetic_test` resource — supports `host`, `port`, `send`, `expect_response`, and `receive_max_bytes` configuration for TCP connectivity monitoring
* Added TCP assertion source (`tcp`) for TCP check assertions
* Fixed `follow_redirects` and `allow_insecure` state handling in `groundcover_synthetic_test` HTTP checks — the SDK changed these fields from `bool` to `*bool`, and the provider now uses an import/normal-read pattern to avoid perpetual diffs from server-side defaults
* Updated groundcover SDK from v1.235.0 to v1.244.0
* Fixed perpetual plan diffs on `groundcover_monitor` when the API returns boolean label values as quoted strings (e.g., `pagerduty: "true"` instead of `pagerduty: true`) — `deepEqual` now treats bool/string equivalents as semantically identical
* Fixed perpetual plan diffs on `groundcover_monitor` when using human-readable durations (e.g., `instantRollup: 10 minutes`) — time normalization now converts human-readable formats to Go duration format before comparison

## 1.11.0

* Removed `groundcover_recurring_silence` resource — backend API is being reworked

## 1.10.0

* Added notification routing support to `groundcover_synthetic_test` monitor block — supports `notification_method`, `connected_apps`, `status_filters`, and `disable_renotification` for controlling how synthetic monitor alerts are delivered
* Added SSL/TLS check support to `groundcover_synthetic_test` resource — supports `host`, `port`, `verify`, `min_version`, `sni`, and `timeout` configuration for proactive certificate and TLS connection monitoring
* Added SSL assertion source (`ssl`) with properties: `certificateValid`, `certificateExpiresIn`, `tlsVersion`, `chainValid`
* Updated groundcover SDK from v1.225.0 to v1.235.0

## 1.9.1

* Added `content_hash` computed attribute to `groundcover_secret` resource — returns FNV1a hash (hex encoded) of the secret content, enabling drift detection for external changes
* Secret resource now uses the GetSecretHash API endpoint to verify secret existence and detect external modifications during `terraform plan` and `terraform apply`
* Secrets deleted outside of Terraform are now properly detected and removed from state
* Updated groundcover SDK from v1.218.0 to v1.225.0
* Fixed `handleApiError` incorrectly mapping non-404 API errors to "resource not found" when the error message contained the substring "not found" — the status code regex now handles go-swagger's `[STATUS_CODE]` error format, and substring-based fallbacks are only used when no HTTP status code can be extracted
* Same fix applied to the "read-only" error mapping to prevent similar false positives
* Fixed dashboard update failing with `CurrentRevision excluded_if` validation error — use `Override: true` instead of sending `CurrentRevision` in update requests
* Deprecated the `override` attribute on `groundcover_dashboard` — it is now always enabled internally and the attribute will be removed in a future version
* Added `TestAccDashboardResource_Update` acceptance test covering name, description, and preset (spec) updates

## 1.9.0

* Added import documentation for all resources so `terraform import` usage is documented in the registry
* Added monitor and notification routing controls to `groundcover_synthetic_test` resource — supports `monitor_name`, `severity`, `issue_summary`, `issue_description`, `no_data_state`, `execution_error_state`, `lookbehind_window`, `renotification_interval`, `enabled_workflows`, and `evaluation_interval` (interval + pending_for)
* Added recurring_silence resource for managing recurring alert silences with daily, weekly, and monthly schedules
* Extracted shared matcher logic into a dedicated module for reuse across silence and recurring silence resources
* Updated groundcover SDK from v1.192.0 to v1.218.0

## 1.8.2

* Added MS-teams connected app documentation and tests.

## 1.8.1

* Fixed incorrect ingestion key `type` documentation — valid values are `sensor`, `rum`, and `thirdParty` (not `ingestion`)
* Added acceptance tests for all ingestion key type options (`sensor`, `rum`, `thirdParty`)

## 1.8.0

* Added traces pipeline resource for configuring traces processing pipelines (singleton resource)
* Updated groundcover SDK from v1.176.0 to v1.192.0

## 1.7.1

* Added AWS CloudWatch `awsNamespaces` (pull all metrics from a namespace) and `withContextTagsOnInfoMetrics` (enrich with resource labels) options and documentation
* Added Clickhouse (query log & custom metrics, system metrics) and PostgreSQL (slow queries & custom metrics, system metrics) examples to data integration resource documentation
* Updated groundcover SDK from v1.154.0 to v1.176.0
* Fixed connected_app resource to preserve plan/state value for the sensitive `data` attribute when the API omits or returns a different value, resolving "inconsistent values for sensitive attribute" errors and apply failures after create/update

## 1.7.0

* Added synthetic_test resource for proactive HTTP endpoint monitoring with assertions, retries, and authentication (basic/bearer with secret store support)
* Updated groundcover SDK from v1.151.0 to v1.154.0

## 1.6.0

* Added connected_app resource for managing integrations with external services (Slack, PagerDuty)
* Added notification_route resource for routing alerts to connected apps based on issue queries and statuses
* Updated groundcover SDK from v1.139.0 to v1.151.0

## 1.5.5

* Added connected_app resource for managing integrations with external services (Slack, PagerDuty)
* Added notification_route resource for routing alerts to connected apps based on issue queries and statuses
* Updated groundcover SDK from v1.139.0 to v1.151.0

## 1.5.4

* Added silence resource for managing alert silences in groundcover
* Updated groundcover SDK from v1.136.0 to v1.139.0
* Resolved critical bug where dashboards were being updated on every Terraform apply even when no logical changes were made, causing unnecessary revision increments and apply loops.
* Comprehensive debug logging: Added extensive debug logging throughout the dashboard resource.
* Enhanced logic to preserve original preset JSON format when semantically identical, preventing format drift cycles that could cause apply loops.
* Added RabbitMQ and Redis Cloud examples to data integration resource documentation

## 1.5.3

* Fixed apply loop bug in monitor resources where `FilterYamlKeysBasedOnTemplate` only looked at the first item in arrays (like `groupBy`), causing optional fields like `alias` that exist in later items to be filtered out, leading to false drift detection and apply loops. The fix merges keys from all array items to capture all possible fields.
* Added Prometheus static targets, Prometheus target discovery, and MongoDB Atlas examples to data integration resource documentation
* Improved automatic normalization of monitor YAML to convert single-line pipe syntax to simple strings
* Improved semantic comparison to ignore formatting differences (trailing newlines, multiline syntax)
* Added normalization for expression fields to handle multiline formatting differences (e.g., expressions split across lines with trailing spaces vs single-line expressions returned by API)
* Updated groundcover SDK from v1.28.0 to v1.136.0

## 1.5.2

* Added GCP and Azure examples to data integration resource documentation

## 1.5.1

* Fixed monitor drift detection false positives causing apply-loops when server returns numeric values in scientific notation (e.g., `5e+06` vs `5000000`)
* Fixed monitor drift detection to ignore `link` field and empty `description`/`annotations` fields that the server doesn't persist

## 1.5.0

* Added secret resource for securely storing sensitive values (API keys, passwords, credentials) and receiving reference IDs for use in other resources

## 1.4.2

* Added automatic retry with exponential backoff for 429 rate limit errors at the HTTP transport level, improving reliability for users provisioning larger scale infrastructure

## 1.4.1

* Fixed policy resource state upgrade from v0.1.x to properly transform data_scope schema (added disabled field and advanced block support)

## 1.4.0

* Added metrics aggregation resource for configuring metrics aggregation rules (singleton resource)
* Updated groundcover SDK from v1.89.0 to v1.126.0

## 1.3.0

* Added advanced data scope support for policy resource, enabling per-data-type filtering rules (logs, metrics, traces, events, workloads)
* Improved docs and examples for monitors, dashboards and data integrations

## 1.2.0

* Added data integration resource for managing data integrations in groundcover

## 1.1.1

* Fixed dashboard resource team field to properly handle null/empty values without causing drift
* Fixed dashboard updates to work in-place instead of requiring destroy/recreate operations
* Fixed API URL normalization to properly handle malformed URLs and missing https:// prefix

## 1.1.0

* Added dashboard resource for managing groundcover dashboards
* Fixed ingestion key resource compatibility with SDK v1.84.0 (deprecated creation_date field)
* Updated groundcover SDK from v1.41.0 to v1.84.0

## 1.0.0

* Aligned and improved documentation for the first stable release milestone
## 0.8.0

* Added `backend_id` as the new standard configuration option (replaces `org_name`, which remains supported for backwards compatibility)
* Added support for in-cloud backend configuration via `GROUNDCOVER_INCLOUD_BACKEND_ID`
* Updated Go version to 1.24

## 0.7.4

* Fixed drift detection with time normalization and empty field removal
* Added state upgrader for policies to handle schema changes

## 0.7.3

* Made `api_url` optional, defaults to production URL

## 0.7.2

* Security updates for dependencies (cloudflare/circl, cli/go-gh)

## 0.7.1

* Fixed duplicate test runs in CI pipeline

## 0.7.0

* Added ingestion key resource for in-cloud backends
* Enhanced test coverage for all resources

## 0.6.0

* Added logs pipeline resource
* Improved YAML parsing utilities

## 0.5.0

* Upgraded the terraform plugin framework module to support terraform v0.12+

## 0.4.0

* Fixed a critical issue with monitor provisioning where some fields like `contextHeaderLabels` and `evaluationInterval` were not updated
