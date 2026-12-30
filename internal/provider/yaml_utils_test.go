package provider

import (
	"context"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

func TestFilterYamlKeysBasedOnTemplate(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name          string
		sourceYaml    string
		templateYaml  string
		expectedYaml  string
		expectError   bool
		errorContains string
	}{
		{
			name:         "both source and template empty strings",
			sourceYaml:   "",
			templateYaml: "",
			expectedYaml: "",
			expectError:  false,
		},
		{
			name:         "empty source with non-empty template",
			sourceYaml:   "",
			templateYaml: "key1: value1\nkey2: value2",
			expectedYaml: "",
			expectError:  false,
		},
		{
			name:         "non-empty source with empty template",
			sourceYaml:   "key1: value1\nkey2: value2\nkey3: value3",
			templateYaml: "",
			expectedYaml: "key1: value1\nkey2: value2\nkey3: value3",
			expectError:  false,
		},
		{
			name: "filtering out extra flat keys from source",
			sourceYaml: `key1: value1
key2: value2
key3: value3
extraKey: extraValue`,
			templateYaml: `key1: template1
key2: template2`,
			expectedYaml: `key1: value1
key2: value2`,
			expectError: false,
		},
		{
			name: "handling nested maps",
			sourceYaml: `rootKey:
  nestedKey1: value1
  nestedKey2: value2
  extraNested: extraValue
otherRoot:
  nested: value
extraRoot: shouldBeFiltered`,
			templateYaml: `rootKey:
  nestedKey1: template1
  nestedKey2: template2
otherRoot:
  nested: template`,
			expectedYaml: `rootKey:
  nestedKey1: value1
  nestedKey2: value2
otherRoot:
  nested: value`,
			expectError: false,
		},
		{
			name: "processing arrays of maps",
			sourceYaml: `items:
  - name: item1
    value: 100
    extraField: shouldBeFiltered
  - name: item2
    value: 200
    extraField: shouldBeFiltered
topLevel: keep`,
			templateYaml: `items:
  - name: template
    value: template
topLevel: template`,
			expectedYaml: `items:
  - name: item1
    value: 100
  - name: item2
    value: 200
topLevel: keep`,
			expectError: false,
		},
		{
			name: "arrays with different structures",
			sourceYaml: `queries:
  - dataType: infra
    operator: eq
    extraField: filtered
  - dataType: logs
    operator: ne
    anotherExtra: filtered`,
			templateYaml: `queries:
  - dataType: template
    operator: template`,
			expectedYaml: `queries:
  - dataType: infra
    operator: eq
  - dataType: logs
    operator: ne`,
			expectError: false,
		},
		{
			name: "mixed scalar and nested values",
			sourceYaml: `scalarKey: scalarValue
nestedKey:
  nested1: value1
  nested2: value2
arrayKey:
  - item1
  - item2
extraScalar: filtered
extraNested:
  shouldBe: filtered`,
			templateYaml: `scalarKey: template
nestedKey:
  nested1: template
arrayKey:
  - template`,
			expectedYaml: `scalarKey: scalarValue
nestedKey:
  nested1: value1
arrayKey:
  - item1
  - item2`,
			expectError: false,
		},
		{
			name: "deep nesting",
			sourceYaml: `level1:
  level2:
    level3:
      level4: deepValue
      extraDeep: filtered
    extraLevel3: filtered
  extraLevel2: filtered`,
			templateYaml: `level1:
  level2:
    level3:
      level4: template`,
			expectedYaml: `level1:
  level2:
    level3:
      level4: deepValue`,
			expectError: false,
		},
		{
			name: "comments should be preserved in structure",
			sourceYaml: `# Main comment
key1: value1  # inline comment
key2: value2
extraKey: filtered  # this should be removed`,
			templateYaml: `# Template comment
key1: template1
key2: template2`,
			// Comments are actually preserved by the goccy/go-yaml parser
			expectedYaml: `# Main comment
key1: value1 # inline comment
key2: value2`,
			expectError: false,
		},
		{
			name: "yaml anchors and aliases",
			sourceYaml: `defaults: &defaults
  timeout: 30s
  retries: 3
  extraDefault: filtered

service1:
  <<: *defaults
  name: service1
  extraField: filtered

service2:
  <<: *defaults
  name: service2`,
			templateYaml: `defaults: &defaults
  timeout: template
  retries: template

service1:
  <<: *defaults
  name: template

service2:
  <<: *defaults
  name: template`,
			// Note: The exact output may vary due to anchor resolution
			expectedYaml: "", // We'll check this separately as anchor handling can be complex
			expectError:  false,
		},
		{
			name: "invalid source YAML",
			sourceYaml: `invalid: yaml: [unclosed bracket
malformed`,
			templateYaml:  `valid: yaml`,
			expectedYaml:  "",
			expectError:   true,
			errorContains: "failed to parse source YAML",
		},
		{
			name:       "invalid template YAML",
			sourceYaml: `valid: yaml`,
			templateYaml: `invalid: yaml: [unclosed bracket
malformed`,
			expectedYaml:  "",
			expectError:   true,
			errorContains: "failed to parse template YAML",
		},
		{
			name: "empty arrays in template",
			sourceYaml: `items:
  - name: item1
    value: 100
  - name: item2
    value: 200`,
			templateYaml: `items: []`,
			// When template has empty array, no structure is provided for filtering
			// so array items become empty objects
			expectedYaml: `items:
  - {}
  - {}`,
			expectError: false,
		},
		{
			name: "template with more complex array structure",
			sourceYaml: `monitors:
  - title: Monitor 1
    severity: critical
    model: threshold
    extraMonitorField: filtered
    queries:
      - dataType: metrics
        operator: eq
        extraQueryField: filtered
  - title: Monitor 2
    severity: warning
    model: anomaly`,
			templateYaml: `monitors:
  - title: template
    severity: template
    model: template
    queries:
      - dataType: template
        operator: template`,
			expectedYaml: `monitors:
  - title: Monitor 1
    severity: critical
    model: threshold
    queries:
      - dataType: metrics
        operator: eq
  - title: Monitor 2
    severity: warning
    model: anomaly`,
			expectError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := FilterYamlKeysBasedOnTemplate(ctx, tt.sourceYaml, tt.templateYaml)

			// Check error expectations
			if tt.expectError {
				if err == nil {
					t.Errorf("FilterYamlKeysBasedOnTemplate() expected error but got none")
					return
				}
				if tt.errorContains != "" && !strings.Contains(err.Error(), tt.errorContains) {
					t.Errorf("FilterYamlKeysBasedOnTemplate() error = %v, expected to contain %v", err, tt.errorContains)
				}
				return
			}

			if err != nil {
				t.Errorf("FilterYamlKeysBasedOnTemplate() unexpected error = %v", err)
				return
			}

			// For the anchor/alias test case, we need special handling
			if tt.name == "yaml anchors and aliases" {
				// Just verify it doesn't error and produces some output
				// The exact format may vary due to anchor resolution complexity
				if result == "" {
					t.Errorf("FilterYamlKeysBasedOnTemplate() with anchors produced empty result")
				}
				return
			}

			// Normalize whitespace for comparison
			expectedNormalized := normalizeYamlForComparison(tt.expectedYaml)
			resultNormalized := normalizeYamlForComparison(result)

			if resultNormalized != expectedNormalized {
				t.Errorf("FilterYamlKeysBasedOnTemplate() result mismatch.\nExpected:\n%s\n\nGot:\n%s", tt.expectedYaml, result)
			}
		})
	}
}

// normalizeYamlForComparison normalizes YAML strings for comparison by trimming whitespace
// and handling minor formatting differences
func normalizeYamlForComparison(yaml string) string {
	// Remove leading/trailing whitespace
	yaml = strings.TrimSpace(yaml)

	// Split into lines and trim each line, then rejoin
	lines := strings.Split(yaml, "\n")
	var trimmedLines []string
	for _, line := range lines {
		trimmed := strings.TrimRight(line, " \t")
		trimmedLines = append(trimmedLines, trimmed)
	}

	return strings.Join(trimmedLines, "\n")
}

// TestNormalizeTimeString tests the time string normalization function directly
func TestNormalizeTimeString(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "5m0s should normalize to 5m",
			input:    "5m0s",
			expected: "5m",
		},
		{
			name:     "30m0s should normalize to 30m",
			input:    "30m0s",
			expected: "30m",
		},
		{
			name:     "5m should remain 5m",
			input:    "5m",
			expected: "5m",
		},
		{
			name:     "30m should remain 30m",
			input:    "30m",
			expected: "30m",
		},
		{
			name:     "1h0m0s should normalize to 1h",
			input:    "1h0m0s",
			expected: "1h",
		},
		{
			name:     "1h30m0s should normalize to 1h30m",
			input:    "1h30m0s",
			expected: "1h30m",
		},
		{
			name:     "non-time strings should be unchanged",
			input:    "hello world",
			expected: "hello world",
		},
		{
			name:     "mixed content with time strings",
			input:    "interval: 5m0s and pendingFor: 30m0s",
			expected: "interval: 5m and pendingFor: 30m",
		},
		{
			name:     "1d should normalize to 24h",
			input:    "1d",
			expected: "24h",
		},
		{
			name:     "7d should normalize to 168h",
			input:    "7d",
			expected: "168h",
		},
		{
			name:     "1w should normalize to 168h",
			input:    "1w",
			expected: "168h",
		},
		{
			name:     "2w should normalize to 336h",
			input:    "2w",
			expected: "336h",
		},
		{
			name:     "1w4h should normalize to 172h",
			input:    "1w4h",
			expected: "172h",
		},
		{
			name:     "digits inside identifier should not be mutated (week)",
			input:    "name: field1w",
			expected: "name: field1w",
		},
		{
			name:     "pendingFor with 1w",
			input:    "pendingFor: 1w",
			expected: "pendingFor: 168h",
		},
		{
			name:     "pendingFor with 1d",
			input:    "pendingFor: 1d",
			expected: "pendingFor: 24h",
		},
		{
			name:     "digits inside identifier should not be mutated",
			input:    "name: field1d",
			expected: "name: field1d",
		},
		{
			name:     "1d4h should normalize to 28h",
			input:    "1d4h",
			expected: "28h",
		},
		{
			name:     "2d12h should normalize to 60h",
			input:    "2d12h",
			expected: "60h",
		},
		{
			name:     "pendingFor with 1d4h",
			input:    "pendingFor: 1d4h",
			expected: "pendingFor: 28h",
		},
		{
			name:     "composite inside identifier should not be mutated",
			input:    "name: field1d4h",
			expected: "name: field1d4h",
		},
		{
			name:     "1d followed by hours word should not match composite",
			input:    "duration: 1dhours",
			expected: "duration: 1dhours",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := normalizeTimeString(tt.input)
			if result != tt.expected {
				t.Errorf("normalizeTimeString(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestDurationNormalizationRejectsIntegerOverflow(t *testing.T) {
	const maxInt = "9223372036854775807"
	const beyondMaxInt = "9223372036854775808"
	tests := []struct {
		name      string
		input     string
		normalize func(string) string
	}{
		{name: "day", input: maxInt + "d", normalize: normalizeDayDurations},
		{name: "week with trailing hour", input: maxInt + "w1h", normalize: normalizeDayDurations},
		{name: "human-readable day", input: maxInt + " days", normalize: normalizeHumanDurations},
		{name: "signed scalar week", input: "-" + maxInt + "w", normalize: normalizeDurationScalar},
		{name: "day count outside integer range", input: beyondMaxInt + "d", normalize: normalizeDayDurations},
		{name: "trailing hour outside integer range", input: "1d" + beyondMaxInt + "h", normalize: normalizeDayDurations},
		{name: "human-readable count outside integer range", input: beyondMaxInt + " days", normalize: normalizeHumanDurations},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.normalize(tt.input); got != tt.input {
				t.Fatalf("normalization overflowed: got %q, want unchanged %q", got, tt.input)
			}
		})
	}

	if _, ok := normalizeDayDurationsChecked(beyondMaxInt + "d"); ok {
		t.Fatal("checked day normalization accepted a count outside the integer range")
	}
	if _, ok := normalizeDayDurationsChecked("1d" + beyondMaxInt + "h"); ok {
		t.Fatal("checked day normalization accepted trailing hours outside the integer range")
	}
	if _, ok := normalizeHumanDurationsChecked(beyondMaxInt + " days"); ok {
		t.Fatal("checked human duration normalization accepted a count outside the integer range")
	}
}

// TestCompareYamlSemantically_EmptyFields tests that server-added empty fields
// don't cause false drift detection (regression test for apply-loop issue)
func TestCompareYamlSemantically_EmptyFields(t *testing.T) {
	tests := []struct {
		name   string
		yaml1  string
		yaml2  string
		expect bool
	}{
		{
			name: "empty annotations should be ignored",
			yaml1: `title: Test Monitor
display:
  header: test
  description: test`,
			yaml2: `title: Test Monitor
display:
  header: test
  description: test
annotations: {}`,
			expect: true,
		},
		{
			name: "nil resourceHeaderLabels should be ignored",
			yaml1: `title: Test Monitor
display:
  header: test
  contextHeaderLabels:
  - cluster`,
			yaml2: `title: Test Monitor
display:
  header: test
  resourceHeaderLabels:
  contextHeaderLabels:
  - cluster`,
			expect: true,
		},
		{
			name: "complete pod crashloopbackoff scenario with all differences",
			yaml1: `title: Terraform - Pod CrashLoopBackOff Detection
display:
  header: 'Pod Crashlooping: {{ alert.labels.namespace }}/{{ alert.labels.pod }}'
  description: Kubernetes pod is on a CrashLoopBackOff
  contextHeaderLabels:
  - cluster
  - namespace
  - workload
  - pod
severity: S2
measurementType: state
model:
  queries:
  - name: threshold_input_query
    expression: last_over_time(avg(groundcover_kube_pod_container_status_waiting_reason{reason="CrashLoopBackOff"})
      by (cluster, namespace, pod, workload)[30m])
    datasourceType: prometheus
    queryType: instant
  thresholds:
  - name: threshold_1
    inputName: threshold_input_query
    operator: gt
    values:
    - 0
labels:
  alert_prod: "true"
  alert_stage: "true"
executionErrorState: OK
noDataState: OK
evaluationInterval:
  interval: 5m0s
  pendingFor: 30m0s`,
			yaml2: `title: Terraform - Pod CrashLoopBackOff Detection
display:
  header: "Pod Crashlooping: {{ alert.labels.namespace }}/{{ alert.labels.pod }}"
  description: Kubernetes pod is on a CrashLoopBackOff
  resourceHeaderLabels:
  contextHeaderLabels:
    - cluster
    - namespace
    - workload
    - pod
severity: S2
measurementType: state
model:
  queries:
    - name: threshold_input_query
      expression: last_over_time(avg(groundcover_kube_pod_container_status_waiting_reason{reason="CrashLoopBackOff"}) by (cluster, namespace, pod, workload)[30m])
      queryType: instant
      datasourceType: prometheus
  thresholds:
    - name: threshold_1
      inputName: threshold_input_query
      operator: gt
      values:
        - 0
labels:
  alert_prod: "true"
  alert_stage: "true"
executionErrorState: OK
noDataState: OK
evaluationInterval:
  interval: 5m
  pendingFor: 30m
annotations: {}`,
			expect: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := CompareYamlSemantically(tt.yaml1, tt.yaml2)
			if err != nil {
				t.Errorf("CompareYamlSemantically() error = %v", err)
				return
			}
			if result != tt.expect {
				t.Errorf("CompareYamlSemantically() = %v, want %v", result, tt.expect)
			}
		})
	}
}

// TestCompareYamlSemantically_TimeNormalization tests that time format differences
// don't cause false drift detection (regression test for apply-loop issue)
func TestCompareYamlSemantically_TimeNormalization(t *testing.T) {
	tests := []struct {
		name   string
		yaml1  string
		yaml2  string
		expect bool
	}{
		{
			name: "5m0s vs 5m should be semantically equal",
			yaml1: `evaluationInterval:
  interval: 5m0s
  pendingFor: 30m0s`,
			yaml2: `evaluationInterval:
  interval: 5m
  pendingFor: 30m`,
			expect: true,
		},
		{
			name: "different time values should not be equal",
			yaml1: `evaluationInterval:
  interval: 5m
  pendingFor: 30m`,
			yaml2: `evaluationInterval:
  interval: 10m
  pendingFor: 30m`,
			expect: false,
		},
		{
			name: "complex YAML with time normalization",
			yaml1: `title: Test Monitor
evaluationInterval:
  interval: 5m0s
  pendingFor: 30m0s
model:
  queries:
    - name: test
      pipeline:
        function:
          name: sum_over_time
          args:
            - 10m0s`,
			yaml2: `title: Test Monitor
evaluationInterval:
  interval: 5m
  pendingFor: 30m
model:
  queries:
    - name: test
      pipeline:
        function:
          name: sum_over_time
          args:
            - 10m`,
			expect: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := CompareYamlSemantically(tt.yaml1, tt.yaml2)
			if err != nil {
				t.Errorf("CompareYamlSemantically() error = %v", err)
				return
			}
			if result != tt.expect {
				t.Errorf("CompareYamlSemantically() = %v, want %v", result, tt.expect)
			}
		})
	}
}

// TestCompareYamlSemantically_NumericTypes tests that numeric type differences
// don't cause false drift detection (regression test for int vs float64 issue)
func TestCompareYamlSemantically_NumericTypes(t *testing.T) {
	tests := []struct {
		name   string
		yaml1  string
		yaml2  string
		expect bool
	}{
		{
			name: "int vs float64 with same value should be equal",
			yaml1: `values:
  - 5000000`,
			yaml2: `values:
  - 5e+06`,
			expect: true,
		},
		{
			name:   "zero as int vs float64 should be equal",
			yaml1:  `threshold: 0`,
			yaml2:  `threshold: 0.0`,
			expect: true,
		},
		{
			name:   "large numbers in scientific notation vs integer",
			yaml1:  `memory_limit: 1610612736`,
			yaml2:  `memory_limit: 1.610612736e+09`,
			expect: true,
		},
		{
			name: "different numeric values should not be equal",
			yaml1: `values:
  - 5000000`,
			yaml2: `values:
  - 6000000`,
			expect: false,
		},
		{
			name: "nested numeric comparison",
			yaml1: `model:
  thresholds:
  - name: threshold_1
    values:
    - 5000000`,
			yaml2: `model:
  thresholds:
  - name: threshold_1
    values:
    - 5e+06`,
			expect: true,
		},
		{
			name: "real world sast monitor scenario",
			yaml1: `title: sast-results-writer-memory
model:
  queries:
  - name: threshold_input_query
    expression: test_query
  thresholds:
  - name: threshold_1
    values:
    - 1610612736
    - 0`,
			yaml2: `title: sast-results-writer-memory
model:
  queries:
  - name: threshold_input_query
    expression: test_query
  thresholds:
  - name: threshold_1
    values:
    - 1.610612736e+09
    - 0`,
			expect: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := CompareYamlSemantically(tt.yaml1, tt.yaml2)
			if err != nil {
				t.Errorf("CompareYamlSemantically() error = %v", err)
				return
			}
			if result != tt.expect {
				t.Errorf("CompareYamlSemantically() = %v, want %v", result, tt.expect)
			}
		})
	}
}

// TestCompareYamlSemantically_IgnoredFields tests that certain fields are ignored during comparison
func TestCompareYamlSemantically_IgnoredFields(t *testing.T) {
	tests := []struct {
		name   string
		yaml1  string
		yaml2  string
		expect bool
	}{
		{
			name: "link field should be ignored",
			yaml1: `title: Test Monitor
display:
  header: test
  link: https://example.com/dashboard`,
			yaml2: `title: Test Monitor
display:
  header: test`,
			expect: true,
		},
		{
			name: "isProvisioned field should be ignored",
			yaml1: `title: Test Monitor
isProvisioned: false`,
			yaml2: `title: Test Monitor
isProvisioned: true`,
			expect: true,
		},
		{
			name: "empty description should be ignored",
			yaml1: `title: Test Monitor
display:
  header: test
  description:`,
			yaml2: `title: Test Monitor
display:
  header: test`,
			expect: true,
		},
		{
			name: "non-empty description should not be ignored",
			yaml1: `title: Test Monitor
display:
  header: test
  description: Important info`,
			yaml2: `title: Test Monitor
display:
  header: test`,
			expect: false,
		},
		{
			name: "empty annotations should be ignored",
			yaml1: `title: Test Monitor
annotations: {}`,
			yaml2:  `title: Test Monitor`,
			expect: true,
		},
		{
			name: "non-empty annotations should not be ignored",
			yaml1: `title: Test Monitor
annotations:
  key: value`,
			yaml2:  `title: Test Monitor`,
			expect: false,
		},
		{
			name: "real world rabbitmq scenario with link and empty fields",
			yaml1: `title: k8s-rabbitmq-nodes-memory
display:
  header: k8s-rabbitmq-nodes-memory
  description:
  link: https://grafana.example.com/dashboard
severity: S2
annotations:`,
			yaml2: `title: k8s-rabbitmq-nodes-memory
display:
  header: k8s-rabbitmq-nodes-memory
severity: S2`,
			expect: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := CompareYamlSemantically(tt.yaml1, tt.yaml2)
			if err != nil {
				t.Errorf("CompareYamlSemantically() error = %v", err)
				return
			}
			if result != tt.expect {
				t.Errorf("CompareYamlSemantically() = %v, want %v", result, tt.expect)
			}
		})
	}
}

// TestDeepEqual_NumericTypes tests the deepEqual function with numeric type differences
func TestDeepEqual_NumericTypes(t *testing.T) {
	tests := []struct {
		name   string
		a      interface{}
		b      interface{}
		expect bool
	}{
		{
			name:   "int vs float64 same value",
			a:      5000000,
			b:      float64(5000000),
			expect: true,
		},
		{
			name:   "int vs float64 zero",
			a:      0,
			b:      float64(0),
			expect: true,
		},
		{
			name:   "int vs float64 different values",
			a:      5000000,
			b:      float64(6000000),
			expect: false,
		},
		{
			name:   "int64 vs float64",
			a:      int64(1610612736),
			b:      float64(1610612736),
			expect: true,
		},
		{
			name:   "string vs int should not be equal",
			a:      "5000000",
			b:      5000000,
			expect: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := deepEqual(tt.a, tt.b)
			if result != tt.expect {
				t.Errorf("deepEqual(%v, %v) = %v, want %v", tt.a, tt.b, result, tt.expect)
			}
		})
	}
}

// Test for edge cases and specific functionality
func TestFilterYamlKeysBasedOnTemplate_EdgeCases(t *testing.T) {
	ctx := context.Background()

	t.Run("template with null values", func(t *testing.T) {
		sourceYaml := `key1: value1
key2: null
key3: value3`
		templateYaml := `key1: template
key2: null`

		result, err := FilterYamlKeysBasedOnTemplate(ctx, sourceYaml, templateYaml)
		if err != nil {
			t.Errorf("FilterYamlKeysBasedOnTemplate() unexpected error = %v", err)
			return
		}

		expected := `key1: value1
key2: null`
		if normalizeYamlForComparison(result) != normalizeYamlForComparison(expected) {
			t.Errorf("FilterYamlKeysBasedOnTemplate() result mismatch.\nExpected:\n%s\n\nGot:\n%s", expected, result)
		}
	})

	t.Run("template with boolean and numeric values", func(t *testing.T) {
		sourceYaml := `boolKey: true
intKey: 42
floatKey: 3.14
stringKey: "hello"
extraKey: filtered`
		templateYaml := `boolKey: false
intKey: 0
floatKey: 0.0
stringKey: "template"`

		result, err := FilterYamlKeysBasedOnTemplate(ctx, sourceYaml, templateYaml)
		if err != nil {
			t.Errorf("FilterYamlKeysBasedOnTemplate() unexpected error = %v", err)
			return
		}

		expected := `boolKey: true
intKey: 42
floatKey: 3.14
stringKey: "hello"`
		if normalizeYamlForComparison(result) != normalizeYamlForComparison(expected) {
			t.Errorf("FilterYamlKeysBasedOnTemplate() result mismatch.\nExpected:\n%s\n\nGot:\n%s", expected, result)
		}
	})

	t.Run("complex array filtering", func(t *testing.T) {
		sourceYaml := `configs:
  - name: config1
    enabled: true
    settings:
      timeout: 30
      retries: 3
      extraSetting: filtered
    extraField: filtered
  - name: config2
    enabled: false
    settings:
      timeout: 60`
		templateYaml := `configs:
  - name: template
    enabled: template
    settings:
      timeout: template
      retries: template`

		result, err := FilterYamlKeysBasedOnTemplate(ctx, sourceYaml, templateYaml)
		if err != nil {
			t.Errorf("FilterYamlKeysBasedOnTemplate() unexpected error = %v", err)
			return
		}

		expected := `configs:
  - name: config1
    enabled: true
    settings:
      timeout: 30
      retries: 3
  - name: config2
    enabled: false
    settings:
      timeout: 60`
		if normalizeYamlForComparison(result) != normalizeYamlForComparison(expected) {
			t.Errorf("FilterYamlKeysBasedOnTemplate() result mismatch.\nExpected:\n%s\n\nGot:\n%s", expected, result)
		}
	})

	// TestFilterYamlKeysBasedOnTemplate_OptionalFieldsInArrays tests the critical bug fix where
	// optional fields (like 'alias') that exist in some array items but not others must be preserved.
	// This is the exact scenario that caused apply loops in monitor resources with groupBy arrays.
	t.Run("optional fields in arrays - groupBy with aliases", func(t *testing.T) {
		// Template has groupBy where first item has no alias, but later items do
		// This simulates the exact bug scenario from monitor.yml
		templateYaml := `model:
  queries:
  - name: threshold_input_query
    sqlPipeline:
      groupBy:
      - key: _bucket_timestamp
        origin: root
        type: string
      - key: podName
        origin: root
        type: string
        alias: pod_name
      - key: container
        origin: root
        type: string
        alias: container`

		// Source YAML has the same structure with values
		sourceYaml := `model:
  queries:
  - name: threshold_input_query
    sqlPipeline:
      groupBy:
      - key: _bucket_timestamp
        origin: root
        type: string
      - key: podName
        origin: root
        type: string
        alias: pod_name
      - key: container
        origin: root
        type: string
        alias: container
      extraField: shouldBeFiltered`

		result, err := FilterYamlKeysBasedOnTemplate(ctx, sourceYaml, templateYaml)
		if err != nil {
			t.Errorf("FilterYamlKeysBasedOnTemplate() unexpected error = %v", err)
			return
		}

		// CRITICAL: The alias fields must be preserved in the filtered result
		// With the buggy code, only the first item's keys (no alias) would be in the template,
		// causing alias fields to be filtered out. With the fix, all keys from all items are merged.
		expected := `model:
  queries:
  - name: threshold_input_query
    sqlPipeline:
      groupBy:
      - key: _bucket_timestamp
        origin: root
        type: string
      - key: podName
        origin: root
        type: string
        alias: pod_name
      - key: container
        origin: root
        type: string
        alias: container`

		resultNormalized := normalizeYamlForComparison(result)
		expectedNormalized := normalizeYamlForComparison(expected)

		if resultNormalized != expectedNormalized {
			t.Errorf("FilterYamlKeysBasedOnTemplate() result mismatch.\nExpected:\n%s\n\nGot:\n%s", expected, result)
		}

		// Additional verification: explicitly check that alias fields are present
		if !strings.Contains(result, "alias: pod_name") {
			t.Errorf("FilterYamlKeysBasedOnTemplate() filtered out 'alias: pod_name' - this indicates the bug is present!")
		}
		if !strings.Contains(result, "alias: container") {
			t.Errorf("FilterYamlKeysBasedOnTemplate() filtered out 'alias: container' - this indicates the bug is present!")
		}
	})
}

// TestRemoveExtraNewlines tests the removeExtraNewlines function
func TestRemoveExtraNewlines(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name: "remove blank lines between fields",
			input: `title: K8s Pod Crash Looping

display:
  header: K8s Pod Crash Looping

  resourceHeaderLabels:
  - workload

  contextHeaderLabels:
  - cluster
  - namespace

severity: S2`,
			expected: `title: K8s Pod Crash Looping
display:
  header: K8s Pod Crash Looping
  resourceHeaderLabels:
  - workload
  contextHeaderLabels:
  - cluster
  - namespace
severity: S2
`,
		},
		{
			name: "remove trailing newlines",
			input: `title: Test Monitor
severity: S1


`,
			expected: `title: Test Monitor
severity: S1
`,
		},
		{
			name: "preserve single newline at end",
			input: `title: Test Monitor
severity: S1
`,
			expected: `title: Test Monitor
severity: S1
`,
		},
		{
			name:     "handle empty string",
			input:    "",
			expected: "",
		},
		{
			name: "single field",
			input: `title: Test Monitor
`,
			expected: `title: Test Monitor
`,
		},
		{
			name: "multiple blank lines at start and end",
			input: `

title: Test Monitor
severity: S1


`,
			expected: `title: Test Monitor
severity: S1
`,
		},
		{
			name:  "blank lines with only spaces",
			input: "title: Test Monitor\n   \nseverity: S1\n  \n",
			expected: `title: Test Monitor
severity: S1
`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := removeExtraNewlines(tt.input)
			if result != tt.expected {
				t.Errorf("removeExtraNewlines() mismatch.\nExpected:\n%q\n\nGot:\n%q", tt.expected, result)
			}
		})
	}
}

// TestNormalizeMonitorYaml_ScopedDurationNormalization verifies day/week duration
// scalars are converted to hours only for actual duration fields, while non-duration
// fields are left untouched — even when their value is exactly a duration token, and
// even when free text merely contains one (BE-2449 scoped fix).
func TestNormalizeMonitorYaml_ScopedDurationNormalization(t *testing.T) {
	ctx := context.Background()

	input := `title: 1w
evaluationInterval:
  interval: 1d
  pendingFor: 1w
description: retry after 1w
notificationSettings:
  renotificationInterval: "2w"
labels:
  window: 1w
  from: -1d
  instantRollup: 1d
  renotificationInterval: 1d
model:
  queries:
  - name: threshold_input_query
    expression: up
    instantRollup: 1w
    relativeTimerange:
      from: -1d
      to: 0m
    rollup:
      function: last
      time: 1d`

	got, err := NormalizeMonitorYaml(ctx, input)
	if err != nil {
		t.Fatalf("NormalizeMonitorYaml() error: %v", err)
	}

	mustContain := []string{
		"interval: 24h",                  // duration field converted
		"pendingFor: 168h",               // duration field converted
		`renotificationInterval: "336h"`, // duration field converted (quoted)
		"from: -24h",                     // signed relativeTimerange.from converted
		"time: 24h",                      // rollup window converted
		"instantRollup: 168h",            // query instant rollup converted
		"title: 1w",                      // non-duration field, exact token: preserved
		"description: retry after 1w",    // free text: preserved
		"window: 1w",                     // non-duration label, exact token: preserved
		"from: -1d",                      // labels.from must not collide with relativeTimerange.from
		"instantRollup: 1d",              // labels.instantRollup must not be converted
		"renotificationInterval: 1d",     // labels.renotificationInterval must not be converted
	}
	for _, want := range mustContain {
		if !strings.Contains(got, want) {
			t.Errorf("normalized YAML missing %q\ngot:\n%s", want, got)
		}
	}
	if strings.Contains(got, "retry after 168h") {
		t.Errorf("free-text description was corrupted:\n%s", got)
	}
}

func TestNormalizeMonitorYAMLDurations_PreservesNonDurationContent(t *testing.T) {
	input := `description: |
  [alert]

  relativeTimerange:
    from: -1d
  Keep this blank line.
model:
  queries:
  - expression: |
      rate(requests_total[5m])
    instantRollup: -1w
    relativeTimerange:
      from: -1d
    labels:
      instantRollup: 1d
labels:
  instantRollup: 1d
`
	want := `description: |
  [alert]

  relativeTimerange:
    from: -1d
  Keep this blank line.
model:
  queries:
  - expression: |
      rate(requests_total[5m])
    instantRollup: -168h
    relativeTimerange:
      from: -24h
    labels:
      instantRollup: 1d
labels:
  instantRollup: 1d
`

	got, err := NormalizeMonitorYAMLDurations(input)
	if err != nil {
		t.Fatalf("NormalizeMonitorYAMLDurations() error: %v", err)
	}
	if got != want {
		t.Errorf("NormalizeMonitorYAMLDurations() mismatch.\nwant:\n%s\ngot:\n%s", want, got)
	}
}

func TestNormalizeMonitorYAMLDurations_FlowAndTaggedKeys(t *testing.T) {
	input := `model: {"queries": [{"instantRollup": "-1w", "relativeTimerange": {"from": !!str -1d}, "labels": {"instantRollup": 1d}}]}
"evaluationInterval": {"interval": 1d, "pendingFor": '1w'}
!!str notificationSettings: {!!str renotificationInterval: "2w"}
`
	want := `model: {"queries": [{"instantRollup": "-168h", "relativeTimerange": {"from": !!str -24h}, "labels": {"instantRollup": 1d}}]}
"evaluationInterval": {"interval": 24h, "pendingFor": '168h'}
!!str notificationSettings: {!!str renotificationInterval: "336h"}
`

	got, err := NormalizeMonitorYAMLDurations(input)
	if err != nil {
		t.Fatalf("NormalizeMonitorYAMLDurations() error: %v", err)
	}
	if got != want {
		t.Errorf("NormalizeMonitorYAMLDurations() mismatch.\nwant:\n%s\ngot:\n%s", want, got)
	}

	var parsed map[string]interface{}
	if err := yaml.Unmarshal([]byte(got), &parsed); err != nil {
		t.Fatalf("normalized flow-style YAML is invalid: %v", err)
	}
}

// TestNormalizeMonitorYaml_RemovesExtraNewlines tests that NormalizeMonitorYaml removes extra newlines
func TestNormalizeMonitorYaml_RemovesExtraNewlines(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name          string
		input         string
		expectedLines []string // We'll check that these lines exist in order without blank lines between them
	}{
		{
			name: "remove blank lines between top-level fields",
			input: `title: K8s Pod Crash Looping

display:
  header: K8s Pod Crash Looping

  resourceHeaderLabels:
  - workload

  contextHeaderLabels:
  - cluster
  - namespace

severity: S2

measurementType: event`,
			expectedLines: []string{
				"display:",
				"  contextHeaderLabels:",
				"  - cluster",
				"  - namespace",
				"  header: K8s Pod Crash Looping",
				"  resourceHeaderLabels:",
				"  - workload",
				"measurementType: event",
				"severity: S2",
				"title: K8s Pod Crash Looping",
			},
		},
		{
			name: "complex yaml with multiple blank lines",
			input: `title: Test Monitor


display:
  header: Test


  description: Test description

severity: S1


model:
  queries:
  - name: test_query


    dataType: metrics`,
			expectedLines: []string{
				"title: Test Monitor",
				"display:",
				"severity: S1",
				"model:",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := NormalizeMonitorYaml(ctx, tt.input)
			if err != nil {
				t.Errorf("NormalizeMonitorYaml() error = %v", err)
				return
			}

			// Check that result doesn't contain any blank lines (except the trailing one)
			lines := strings.Split(strings.TrimRight(result, "\n"), "\n")
			for _, line := range lines {
				if strings.TrimSpace(line) == "" {
					t.Errorf("NormalizeMonitorYaml() result contains blank line:\n%q", result)
					break
				}
			}

			// Check that expected lines exist in the output
			for _, expectedLine := range tt.expectedLines {
				if !strings.Contains(result, expectedLine) {
					t.Errorf("NormalizeMonitorYaml() result missing expected line: %q\nGot:\n%s", expectedLine, result)
				}
			}

			// Check that result ends with exactly one newline
			// Check for double newline first, then single newline
			if strings.HasSuffix(result, "\n\n") || !strings.HasSuffix(result, "\n") {
				t.Errorf("NormalizeMonitorYaml() result should end with exactly one newline, got:\n%q", result)
			}
		})
	}
}

// TestIssue48_HumanReadableDurationNormalization tests that human-readable durations
// like "10 minutes" are normalized to Go duration format "10m" for semantic comparison.
// This prevents perpetual diffs when the API returns Go-format durations but the user
// writes human-readable durations in their Terraform config.
// See: https://github.com/groundcover-com/terraform-provider-groundcover/issues/48
func TestIssue48_HumanReadableDurationNormalization(t *testing.T) {
	tests := []struct {
		name     string
		userYaml string
		apiYaml  string
	}{
		{
			name:     "10 minutes vs 10m",
			userYaml: "instantRollup: 10 minutes",
			apiYaml:  "instantRollup: 10m",
		},
		{
			name:     "5 minutes vs 5m",
			userYaml: "instantRollup: 5 minutes",
			apiYaml:  "instantRollup: 5m",
		},
		{
			name:     "1 hour vs 1h",
			userYaml: "interval: 1 hour",
			apiYaml:  "interval: 1h",
		},
		{
			name:     "30 seconds vs 30s",
			userYaml: "timeout: 30 seconds",
			apiYaml:  "timeout: 30s",
		},
		{
			name:     "1 minute vs 1m",
			userYaml: "interval: 1 minute",
			apiYaml:  "interval: 1m",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			same, err := CompareYamlSemantically(tc.userYaml, tc.apiYaml)
			if err != nil {
				t.Fatalf("CompareYamlSemantically failed: %v", err)
			}
			if !same {
				t.Errorf("Human-readable duration not treated as semantically equal to Go duration format")
			}
		})
	}
}

// TestIssue48_FullMonitorYamlRoundTrip tests the full round-trip of a monitor YAML
// that uses human-readable durations, simulating the Create -> Read -> Plan cycle.
func TestIssue48_FullMonitorYamlRoundTrip(t *testing.T) {
	ctx := context.Background()

	userYaml := `title: "[Terraform] ArgoCD Secret Key Missing"
display:
  header: "ArgoCD Secret Key Missing on cluster {{labels.cluster}}"
  description: |
    Cluster: {{labels.cluster}}
    This Monitor fires when the ArgoCD server secret key is missing, which may lead to authentication issues.
  resourceHeaderLabels: []
  contextHeaderLabels:
    - cluster
severity: S2
model:
  queries:
    - name: threshold_input_query
      dataType: logs
      expression: '"server.secretkey is missing" | stats by (cluster) count() count_all_result'
      instantRollup: 10 minutes
  thresholds:
    - name: threshold_1
      inputName: threshold_input_query
      operator: gt
      values:
        - 10
labels:
  type: infra
  pagerduty: true
annotations: {}
executionErrorState: OK
noDataState: OK
evaluationInterval:
  interval: 1m
  pendingFor: 0s
notificationSettings:
  renotificationInterval: 4h
  method: notificationRoutes
measurementType: event
isPaused: false`

	// Simulate API response: "10 minutes" -> "10m"
	apiResponseYaml := strings.ReplaceAll(userYaml, "10 minutes", "10m")

	normalized1, err := NormalizeMonitorYaml(ctx, userYaml)
	if err != nil {
		t.Fatalf("NormalizeMonitorYaml(userYaml) failed: %v", err)
	}
	normalized2, err := NormalizeMonitorYaml(ctx, apiResponseYaml)
	if err != nil {
		t.Fatalf("NormalizeMonitorYaml(apiYaml) failed: %v", err)
	}

	same, err := CompareYamlSemantically(normalized1, normalized2)
	if err != nil {
		t.Fatalf("CompareYamlSemantically failed: %v", err)
	}
	if !same {
		t.Errorf("User YAML and API response (with '10m' instead of '10 minutes') are not semantically equal - perpetual diff!")
	}
}

// TestIssue48_BoolStringEquivalence tests that boolean values are treated as
// semantically equal to their string representations, since the API may convert
// boolean label values to quoted strings (e.g., pagerduty: true -> pagerduty: "true").
func TestIssue48_BoolStringEquivalence(t *testing.T) {
	tests := []struct {
		name     string
		userYaml string
		apiYaml  string
	}{
		{
			name:     "bool true vs string true",
			userYaml: "labels:\n  pagerduty: true",
			apiYaml:  "labels:\n  pagerduty: \"true\"",
		},
		{
			name:     "bool false vs string false",
			userYaml: "labels:\n  enabled: false",
			apiYaml:  "labels:\n  enabled: \"false\"",
		},
		{
			name:     "multiple labels with mixed types",
			userYaml: "labels:\n  pagerduty: true\n  type: infra",
			apiYaml:  "labels:\n  pagerduty: \"true\"\n  type: infra",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			same, err := CompareYamlSemantically(tc.userYaml, tc.apiYaml)
			if err != nil {
				t.Fatalf("CompareYamlSemantically failed: %v", err)
			}
			if !same {
				t.Errorf("Bool/string equivalence not handled - causes perpetual diffs when API converts booleans to strings")
			}
		})
	}
}

// TestNormalizeHumanDurations tests the normalizeHumanDurations function directly.
func TestNormalizeHumanDurations(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"10 minutes", "10m"},
		{"5 minutes", "5m"},
		{"1 minute", "1m"},
		{"1 hour", "1h"},
		{"2 hours", "2h"},
		{"30 seconds", "30s"},
		{"1 second", "1s"},
		{"1 day", "24h"},
		{"2 days", "48h"},
		{"no duration here", "no duration here"},
		{"10m", "10m"},
		{"1h30m", "1h30m"},
		{"mixed 5 minutes and 10m", "mixed 5m and 10m"},
	}

	for _, tc := range tests {
		t.Run(tc.input, func(t *testing.T) {
			result := normalizeHumanDurations(tc.input)
			if result != tc.expected {
				t.Errorf("normalizeHumanDurations(%q) = %q, want %q", tc.input, result, tc.expected)
			}
		})
	}
}

func TestYamlSemanticallyEqual(t *testing.T) {
	const pipeline = `ottlRules:
- ruleName: test-rule
  conditions:
    - container_name == "nginx"
  statements:
    - set(attributes["test.key"], "test-value")
`

	tests := []struct {
		name     string
		a        string
		b        string
		expected bool
	}{
		{
			name:     "identical strings",
			a:        pipeline,
			b:        pipeline,
			expected: true,
		},
		{
			name:     "both empty",
			a:        "",
			b:        "",
			expected: true,
		},
		{
			name: "sequence indentation differs",
			a:    pipeline,
			b: `ottlRules:
  - ruleName: test-rule
    conditions:
      - container_name == "nginx"
    statements:
      - set(attributes["test.key"], "test-value")
`,
			expected: true,
		},
		{
			name: "mapping key order differs",
			a:    pipeline,
			b: `ottlRules:
- conditions:
    - container_name == "nginx"
  statements:
    - set(attributes["test.key"], "test-value")
  ruleName: test-rule
`,
			expected: true,
		},
		{
			name:     "trailing newline differs",
			a:        pipeline,
			b:        strings.TrimRight(pipeline, "\n"),
			expected: true,
		},
		{
			name: "comments added",
			a:    pipeline,
			b: `# managed by terraform
ottlRules:
- ruleName: test-rule # drop nginx noise
  conditions:
    - container_name == "nginx"
  statements:
    - set(attributes["test.key"], "test-value")
`,
			expected: true,
		},
		{
			name:     "scalar quoting style differs",
			a:        "ottlRules:\n- ruleName: test-rule\n",
			b:        "ottlRules:\n- ruleName: \"test-rule\"\n",
			expected: true,
		},
		{
			name:     "scalar value differs",
			a:        "ottlRules:\n- ruleName: test-rule\n",
			b:        "ottlRules:\n- ruleName: other-rule\n",
			expected: false,
		},
		{
			name:     "sequence order differs",
			a:        "ottlRules:\n- ruleName: a\n- ruleName: b\n",
			b:        "ottlRules:\n- ruleName: b\n- ruleName: a\n",
			expected: false,
		},
		{
			name:     "key present with null value vs key missing",
			a:        "ottlRules:\n- ruleName: a\n  conditions:\n",
			b:        "ottlRules:\n- ruleName: a\n",
			expected: false,
		},
		{
			name:     "empty sequence vs missing key",
			a:        "ottlRules: []\n",
			b:        "{}\n",
			expected: false,
		},
		{
			name:     "empty vs non-empty document",
			a:        "",
			b:        pipeline,
			expected: false,
		},
		{
			name:     "comment-only document equals empty document",
			a:        "# nothing configured\n",
			b:        "",
			expected: true,
		},
		{
			name:     "int and float scalars are not interchangeable",
			a:        "maxSize: 1\n",
			b:        "maxSize: 1.0\n",
			expected: false,
		},
		{
			name:     "durations are compared verbatim",
			a:        "flushInterval: 60s\n",
			b:        "flushInterval: 1m\n",
			expected: false,
		},
		{
			name:     "invalid yaml falls back to string comparison and differs",
			a:        "ottlRules:\n- ruleName: a\n",
			b:        "ottlRules:\n\tbad: \ttab-indented\n",
			expected: false,
		},
		{
			name:     "identical invalid yaml is still equal",
			a:        "ottlRules:\n\tbad: \ttab-indented\n",
			b:        "ottlRules:\n\tbad: \ttab-indented\n",
			expected: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := YamlSemanticallyEqual(tc.a, tc.b); got != tc.expected {
				t.Errorf("YamlSemanticallyEqual() = %v, want %v\na:\n%s\nb:\n%s", got, tc.expected, tc.a, tc.b)
			}
			// The comparison must be symmetric.
			if got := YamlSemanticallyEqual(tc.b, tc.a); got != tc.expected {
				t.Errorf("YamlSemanticallyEqual() is not symmetric: got %v, want %v\na:\n%s\nb:\n%s", got, tc.expected, tc.a, tc.b)
			}
		})
	}
}

func TestNormalizeCompoundSubSecondDurations(t *testing.T) {
	for _, prefix := range []string{"1h", "2m", "1h30m"} {
		for _, unit := range []string{"ms", "us", "µs", "μs", "ns"} {
			duration := prefix + "500" + unit
			t.Run(duration, func(t *testing.T) {
				if got := normalizeTimeString(duration); got != duration {
					t.Errorf("normalizeTimeString(%q) = %q, want %q", duration, got, duration)
				}
				yaml := "for: " + duration
				if got := NormalizeTimeStringsInYaml(yaml); got != yaml {
					t.Errorf("NormalizeTimeStringsInYaml(%q) = %q, want %q", yaml, got, yaml)
				}
			})
		}
	}
}

func TestNormalizeTimeString_SubSecond(t *testing.T) {
	inputs := []string{
		"100ms", "90ms", "500ms", "0ms", "250us", "250\u00b5s", "250\u03bcs", "10ns", "1.5ms", "100.5us",
	}
	for _, in := range inputs {
		t.Run(in, func(t *testing.T) {
			if got := normalizeTimeString(in); got != in {
				t.Errorf("normalizeTimeString(%q) = %q, want unchanged", in, got)
			}
			if got := NormalizeTimeStringsInYaml("for: " + in); got != "for: "+in {
				t.Errorf("NormalizeTimeStringsInYaml(%q) = %q, want unchanged", "for: "+in, got)
			}
		})
	}

	mixed := map[string]string{
		"1s500ms":       "1s500ms",
		"1m0s500ms":     "1m500ms",
		"1h500ms":       "1h500ms",
		"2m500ms":       "2m500ms",
		"1h30m500ms":    "1h30m500ms",
		"1h30m10s500ms": "1h30m10s500ms",
	}
	for in, want := range mixed {
		if got := normalizeTimeString(in); got != want {
			t.Errorf("normalizeTimeString(%q) = %q, want %q", in, got, want)
		}
	}

	durations := map[time.Duration]string{
		100 * time.Millisecond:  "100ms",
		500 * time.Millisecond:  "500ms",
		250 * time.Microsecond:  "250\u00b5s",
		10 * time.Nanosecond:    "10ns",
		1500 * time.Millisecond: "1.5s",
	}
	for d, want := range durations {
		if got := monitorV2DurationToString(d); got != want {
			t.Errorf("monitorV2DurationToString(%v) = %q, want %q", d, got, want)
		}
	}
}
