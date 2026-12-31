terraform {
  required_providers {
    groundcover = {
      source = "groundcover-com/groundcover"
    }
  }
}

# Configure the groundcover Provider
provider "groundcover" {
  # api_key can be set via the GROUNDCOVER_API_KEY environment variable
  # backend_id can be set via the GROUNDCOVER_BACKEND_ID environment variable
  # api_url can be set via the GROUNDCOVER_API_URL environment variable (optional)
}

# The password that the examples below pass in `credentials`. Set it with
# TF_VAR_integration_password, for example from the secret store of your CI.
variable "integration_password" {
  type      = string
  sensitive = true
  ephemeral = true # keeps it out of Terraform's plan and state
}

# Example: AWS DataIntegration (consolidated)
# A single integration that carries one sub-config block per AWS capability.
# `regions`, `roleArn`, `stsRegion` and `scrapeInterval` are integration-wide and are
# inherited by every capability - there is no per-capability override, and setting one
# of those keys inside a capability block is rejected as an unknown key.
# To scrape different regions or assume a different role per capability, create a
# second groundcover_dataintegration of type "aws".
# Required IAM permissions:
#   vpc      - ec2:DescribeSubnets
#   dynamodb - dynamodb:ListTables, dynamodb:DescribeTable
#   rds      - rds:DescribeDBInstances, logs:GetLogEvents
resource "groundcover_dataintegration" "aws_example" {
  type = "aws"
  config = jsonencode({
    version = 1
    name    = "prod-aws"
    enabled = true
    # required; every entry must be a valid AWS region
    regions = ["us-east-1", "eu-west-1"]
    # omit or leave empty for same-account access
    roleArn   = "arn:aws:iam::123456789012:role/groundcover"
    stsRegion = "us-east-1"
    # required, minimum 1m - applies to every capability of this integration
    scrapeInterval = "5m"
    labelSettings = {
      extraLabels = { env = "prod" }
    }
    # capability blocks - an empty block ({}) is treated as absent, so set at least one field
    vpc = {
      enabled = true
      # empty means every subnet in each configured region
      subnetIds = []
    }
    dynamodb = {
      enabled = true
      # empty means every table in each configured region
      tableNames = []
    }
    rds = {
      enabled = true
      # empty means every instance in each configured region
      dbInstanceIdentifiers = []
    }
  })
  is_paused = false
}

# Example: CloudWatch DataIntegration
# For a full list of supported AWS metrics and statistics, visit the official CloudWatch documentation:
# https://docs.aws.amazon.com/AmazonCloudWatch/latest/monitoring/aws-services-cloudwatch-metrics.html
resource "groundcover_dataintegration" "cloudwatch_example" {
  type = "cloudwatch"
  config = jsonencode({
    name      = "test-cloudwatch"
    version   = 1
    stsRegion = "us-east-1"
    regions   = ["us-east-1", "us-east-2"]
    roleArn   = "arn:aws:iam::123456789012:role/test-role"
    # use awsNamespaces to pull all metrics from a namespace, or awsMetrics to pull specific metrics
    awsNamespaces = ["AWS/ApplicationELB"]
    awsMetrics = [
      {
        namespace = "AWS/EC2"
        metrics = [
          {
            name       = "CPUUtilization"
            statistics = ["Average"]
          }
        ]
      }
    ]
    # Namespaces outside groundcover's presets - for those, awsNamespaces/awsMetrics are
    # rejected. Each entry must list the metrics to collect; statistics default per metric.
    customNamespaces = [
      {
        namespace = "MyCompany/Billing"
        metrics = [
          {
            name       = "InvoiceTotal"
            statistics = ["Maximum"]
          }
        ]
      }
    ]
    # Restrict discovery to resources carrying these tags. Key is case-sensitive; value is a
    # regex. A resource must match every entry to be scraped.
    searchTags = [
      {
        key   = "Environment"
        value = "prod|staging"
      }
    ]
    labelSettings = {
      extraLabels = { env = "prod" }
    }
    # use this parameter to enrich with resource labels
    withContextTagsOnInfoMetrics = true
    # Discover resources through the AWS inventory API in addition to CloudWatch's own
    # listing, so resources that have not emitted a metric yet still appear. Defaults to true.
    withInventoryDiscovery = true
    # Optional throttling of the AWS API calls, for accounts that hit CloudWatch rate limits.
    # Omitted keys keep their defaults: listMetrics 1, getMetricData 5,
    # getMetricStatistics 5, listInventory 10.
    apiConcurrencyLimits = {
      listMetrics         = 1
      getMetricData       = 5
      getMetricStatistics = 5
      listInventory       = 10
    }
    scrapeInterval = 300000000000
    exporters      = ["prometheus"]
  })
  is_paused = false
}

# Example: GCP Metrics DataIntegration
# For a full list of supported GCP metrics, visit the official GCP documentation:
# https://cloud.google.com/monitoring/api/metrics_gcp
resource "groundcover_dataintegration" "gcp_example" {
  type = "gcpmetrics"
  config = jsonencode({
    name                 = "test-gcp"
    version              = 1
    enabled              = true
    targetServiceAccount = "demo@gcp-demo-project.iam.gserviceaccount.com"
    regions              = ["us-west1"]
    metricPrefixes       = ["cloudsql.googleapis.com", "compute.googleapis.com"]
    projectIDs           = ["gcp-demo-project"]
    scrapeInterval       = 300000000000
    exporters            = ["prometheus"]
    labelSettings = {
      extraLabels = { env = "prod" }
    }
  })
  is_paused = false
}

# Example: Azure Metrics DataIntegration
# For a full list of supported Azure metrics, visit the official Azure Monitor documentation:
# https://learn.microsoft.com/en-us/azure/azure-monitor/reference/metrics-index
resource "groundcover_dataintegration" "azure_example" {
  type = "azuremetrics"
  config = jsonencode({
    name          = "Azure demo"
    version       = 1
    subscriptions = ["b3128f7e-54df-4d2e-9c3e-93a4f1f8c9a0"]
    regions       = ["australiaeast"]
    azureMetrics = [
      {
        resourceType = "Microsoft.Compute/virtualMachines"
        metrics = [
          { name = "Available Memory Bytes" }
        ]
        aggregations = ["Average", "Maximum", "Minimum"]
      }
    ]
    # Pull Azure resource tags onto every metric of a discovered resource as a label.
    # A tag named "env" arrives as the label "env" - the name is lowercased and any
    # character outside [a-z0-9_] becomes an underscore.
    # An entry may carry options after a "?", as a URL query string:
    #   env?inherit             fall back to the resource group, then the subscription,
    #                           when the resource itself is untagged
    #   owner?name=team         emit the tag under a different label name
    #   team?source=resourcegroup   read the value from a specific scope
    #                           (resource | resourceGroup | subscription)
    # A tag whose resulting label collides with an extraLabels key, or with the
    # azure_sku_tier / azure_sku_name labels the integration generates from the resource
    # sku, is rejected - rename one of them with ?name=.
    resourceTags = [
      "Environment",
      "Owner?name=team",
      "CostCenter?inherit"
    ]
    # Narrow the dimensions Azure Monitor splits each metric by. Omit to keep the defaults.
    includedDimensions    = ["VMName"]
    azureCloudEnvironment = "AzurePublicCloud"
    scrapeInterval        = 300000000000
    labelSettings = {
      extraLabels = { env = "prod" }
    }
    exporters = ["prometheus"]
  })
  is_paused = false
}

# Example: Azure Metrics by resource type
# azureResourceTypes pulls every preset metric for a resource type, as the counterpart to
# azureMetrics naming individual metrics. At least one of the two must be set, and every
# resource type in either must exist in groundcover's Azure presets.
resource "groundcover_dataintegration" "azure_storage_example" {
  type = "azuremetrics"
  config = jsonencode({
    name          = "Azure storage"
    version       = 1
    subscriptions = ["b3128f7e-54df-4d2e-9c3e-93a4f1f8c9a0"]
    regions       = ["australiaeast"]

    azureResourceTypes = ["Microsoft.Storage/storageAccounts"]

    # Some resource types expose several levels of metrics. Set metricNamespace to the
    # sub-level you want; for example blob metrics live under
    # Microsoft.Storage/storageAccounts/blobServices while the resource type stays
    # Microsoft.Storage/storageAccounts.
    metricNamespace = "Microsoft.Storage/storageAccounts/blobServices"

    # Optional Azure Resource Graph filter appended to the discovery query, to scope
    # collection further than subscriptions and regions do.
    resourceGraphQueryFilter = "| where tags['Environment'] =~ 'prod'"

    # Optional Go templates for the emitted metric name and help text.
    metricNameTemplate = "azure_{{ .Type }}_{{ .Metric }}_{{ .Aggregation }}_{{ .Unit }}"
    metricHelpTemplate = "Azure metric {{ .Metric }} for {{ .Type }}"

    resourceTags   = ["Environment", "Owner?name=team"]
    scrapeInterval = 300000000000
    labelSettings = {
      extraLabels = { env = "prod" }
    }
    exporters = ["prometheus"]
  })
  is_paused = false
}

# Example: Prometheus Static Targets
resource "groundcover_dataintegration" "prometheus_static_example" {
  type = "prometheusscrape"
  config = jsonencode({
    version        = 1
    enabled        = true
    name           = "prometheus-static-config"
    scheme         = "https"
    metricsPath    = "/metrics"
    scrapeInterval = 30000000000
    scrapeTimeout  = 10000000000

    staticTargets = [
      "prometheus-target.example.com:9090"
    ]

    exporters = [
      "prometheus"
    ]

    metricsRelabels = {
      # List of regex of metrics to keep. All other metrics will be dropped.
      keepRegex = [
        "[*]cpu[*]"
      ]

      # List of regex of metrics to drop
      dropRegex = [
        "DB1[*]"
      ]
      raw = <<-EOT
# additional relabeling rules that can be applied such as adding a prefix
  - action: labelmap
    replacement: "groundcover_$1"
EOT
    }

    labelSettings = {
      extraLabels = {
        env = "prod"
      }
    }

    authentication = {
      basicAuth = {
        username = "prometheus-user"
      }
    }
  })
  credentials         = { "authentication.basicAuth.password" = var.integration_password }
  credentials_version = 1
  is_paused           = false
}

# Example: Prometheus HTTPs Target Discovery
resource "groundcover_dataintegration" "prometheus_discovery_example" {
  type = "prometheusscrape"

  config = jsonencode({
    version = 1
    enabled = true
    name    = "Target discovery scraping example"

    exporters = [
      "prometheus"
    ]

    # Durations are numeric (nanoseconds), preserved as-is
    scrapeInterval = 30000000000
    scrapeTimeout  = 10000000000

    metricsPath = "/metrics"
    scheme      = "http"

    # provide the host details for discovery
    httpDiscovery = {
      url = "https://cloud.mongodb.com/prometheus/v1.0/groups/example"

      authentication = { # Authentication for the discovery endpoint
        basicAuth = {
          username = "prom_user_6909b9ab19480f045c1f2eca"
        }
      }
    }
    # Relabeling options on discovered targets. keepRegex - drop all targets which don't comply with this rule. dropRegex - drop all targets which comply with this rule.
    targetsRelabels = {
      keepRegex = [
        ".*shard-00-02.*"
      ]
      dropRegex = [
        ".*shard-00-01.*"
      ]
    }

    authentication = { # Authentication for scraping discovered targets
      basicAuth = {
        username = "prom_user_6909b9ab19480f045c1f2eca"
      }
    }

    metricsRelabels = {
      # List of regex of metrics to keep. All other metrics will be dropped.
      keepRegex = [
        "[*]cpu[*]"
      ]
      dropRegex = [
        "DB1[*]"
      ]
      raw = <<-EOT
# additional relabeling rules that can be applied such as adding a prefix
  - action: labelmap
    replacement: "groundcover_$1"
EOT
    }

    labelSettings = {
      extraLabels = {
        env = "prod"
      }
    }
  })

  credentials = {
    "authentication.basicAuth.password"               = var.integration_password
    "httpDiscovery.authentication.basicAuth.password" = var.integration_password
  }
  credentials_version = 1
  is_paused           = false
}

# Example: MongoDB Atlas
resource "groundcover_dataintegration" "mongodb_atlas_example" {
  type = "mongoatlasscrape"

  config = jsonencode({
    version = 1
    enabled = true
    name    = "MongoDB Atlas example"

    exporters = [
      "prometheus"
    ]

    # Durations are numeric (nanoseconds), preserved as-is
    scrapeInterval = 30000000000
    scrapeTimeout  = 10000000000

    metricsPath = "/metrics"
    scheme      = "http"

    # provide the host details for discovery
    httpDiscovery = {
      url = "https://cloud.mongodb.com/prometheus/v1.0/groups/example/discovery"

      authentication = { # Authentication for the discovery endpoint
        basicAuth = {
          username = "prom_user_6909b9ab19480f045c1f2eca"
        }
      }
    }
    # Relabeling options on discovered targets. keepRegex - drop all targets which don't comply with this rule. dropRegex - drop all targets which comply with this rule.
    targetsRelabels = {
      keepRegex = [
        ".*shard-00-02.*"
      ]
      dropRegex = [
        ".*shard-00-01.*"
      ]
    }

    authentication = { # Authentication for scraping discovered targets
      basicAuth = {
        username = "prom_user_6909b9ab19480f045c1f2eca"
      }
    }

    metricsRelabels = {
      # List of regex of metrics to keep. All other metrics will be dropped.
      keepRegex = []
      dropRegex = [
        "[*]catalogStats[*]"
      ]
      raw = <<-EOT
# additional relabeling rules that can be applied such as adding a prefix
  - action: labelmap
    replacement: "groundcover_$1"
EOT
    }

    labelSettings = {
      extraLabels = {
        env = "prod"
      }
    }
  })

  credentials = {
    "authentication.basicAuth.password"               = var.integration_password
    "httpDiscovery.authentication.basicAuth.password" = var.integration_password
  }
  credentials_version = 1
  is_paused           = false
}

# Example: RabbitMQ
resource "groundcover_dataintegration" "rabbitmq_example" {
  type = "rabbitscrape"

  config = jsonencode({
    version = 1
    enabled = true
    name    = "RabbitMQ example"

    exporters = [
      "prometheus"
    ]

    # Durations are numeric (nanoseconds), preserved as-is
    scrapeInterval = 30000000000
    scrapeTimeout  = 10000000000

    metricsPath = "/metrics"
    scheme      = "https"

    # provide the list of hosts to scrape from
    staticTargets = [
      "myserver1:9090",
      "myserver2:9090"
    ]

    # Relabeling options on discovered targets. keepRegex - drop all targets which don't comply with this rule. dropRegex - drop all targets which comply with this rule.
    targetsRelabels = {
      keepRegex = [
        ".*shard-00-02.*"
      ]
      dropRegex = [
        ".*shard-00-01.*"
      ]
    }

    authentication = {
      basicAuth = {
        username = "prom_user_6909b9ab19480f045c1f2eca"
      }
    }

    metricsRelabels = {
      # List of regex of metrics to keep. All other metrics will be dropped.
      keepRegex = []
      dropRegex = [
        "[*]catalogStats[*]"
      ]
      raw = <<-EOT
# additional relabeling rules that can be applied such as adding a prefix
  - action: labelmap
    replacement: "groundcover_$1"
EOT
    }

    labelSettings = {
      extraLabels = {
        env = "prod"
      }
    }
  })

  credentials         = { "authentication.basicAuth.password" = var.integration_password }
  credentials_version = 1
  is_paused           = false
}

# Example: Redis Cloud
resource "groundcover_dataintegration" "rediscloud_example" {
  type = "rediscloudscrape"

  config = jsonencode({
    version = 1
    enabled = true
    name    = "Redis Cloud example"

    exporters = [
      "prometheus"
    ]

    # Durations are numeric (nanoseconds), preserved as-is
    scrapeInterval = 30000000000
    scrapeTimeout  = 10000000000

    metricsPath = "/metrics"
    scheme      = "https"

    # Structured Redis Cloud targets. groundcover composes the metrics URL from them, as
    # https://<regionSlug>.redisenterprisecloud.com/v1/<accountId>/subscriptions/<subscriptionId>/databases/<databaseId>/metrics
    # Raw staticTargets URLs are still accepted and are merged with these, but prefer this
    # form so the URL layout stays groundcover's concern.
    redisCloudStaticTargets = [
      {
        regionSlug     = "us-east-1"
        accountId      = "12345"
        subscriptionId = "67890"
        databaseId     = "13579"
      }
    ]

    # Relabeling options on discovered targets. keepRegex - drop all targets which don't comply with this rule. dropRegex - drop all targets which comply with this rule.
    targetsRelabels = {
      keepRegex = [
        ".*shard-00-02.*"
      ]
      dropRegex = [
        ".*shard-00-01.*"
      ]
    }

    authentication = {
      headerAuth = {
        key = "bearer_token"
      }
    }

    metricsRelabels = {
      # List of regex of metrics to keep. All other metrics will be dropped.
      keepRegex = []
      dropRegex = [
        "[*]catalogStats[*]"
      ]
      raw = <<-EOT
# additional relabeling rules that can be applied such as adding a prefix
  - action: labelmap
    replacement: "groundcover_$1"
EOT
    }

    labelSettings = {
      extraLabels = {
        env = "prod"
      }
    }
  })

  credentials         = { "authentication.headerAuth.value" = var.integration_password }
  credentials_version = 1
  is_paused           = false
}

# Example: ClickHouse database monitoring
# The integration user needs SELECT on system.*. Cluster mode also requires:
# GRANT REMOTE ON *.* TO groundcover;
resource "groundcover_dataintegration" "clickhouse_dbm" {
  type = "clickhousedbm"

  # Runs the integration from this groundcover cluster's integrations agent instead of the
  # backend. Required here because the password below is a secretRef::k8s:: reference, which
  # only the cluster-level agent can resolve. To run the integration in the backend instead,
  # drop `cluster` and set the password in `credentials`.
  cluster   = "production-cluster"
  is_paused = false

  config = jsonencode({
    version = 1
    enabled = true
    name    = "production-clickhouse"

    host         = "clickhouse.example.com"
    port         = 9440
    protocol     = "native"
    database     = "default"
    secure       = true
    skipVerify   = false
    dialTimeout  = "10s"
    queryTimeout = "30s"

    authentication = {
      basicAuth = {
        username = "default"

        # Refers to an existing Kubernetes secret in the cluster set above, as
        # secretRef::k8s::<namespace>::<secret-name>::<key>. Create that secret in the
        # cluster yourself.
        password = "secretRef::k8s::groundcover::groundcover-clickhouse::admin-password"
      }
    }

    clusterMode = true
    clusterName = "default"

    labelSettings = {
      extraLabels = {
        environment = "production"
        team        = "database-platform"
      }
    }

    # Built-in health metrics are Prometheus metrics. The top-level interval
    # controls their collection cadence. Capacity and events use curated
    # defaults when their optional include lists are omitted.
    interval        = "1m"
    ignoreDatabases = ["system", "information_schema"]
    healthMetrics = {
      enabled = true
      topN    = 50
      groups = {
        parts         = { enabled = true }
        merges        = { enabled = true }
        mutations     = { enabled = true }
        replication   = { enabled = true }
        connections   = { enabled = true }
        capacity      = { enabled = true }
        events        = { enabled = true }
        detachedParts = { enabled = true }
        tableSizes    = { enabled = true }
        viewRefreshes = { enabled = true }
        dictionaries  = { enabled = true }
      }
    }

    # Query logs are collected as traces, independently of health metrics.
    tables = {
      queryLog = {
        enabled       = true
        filterInserts = true
      }

      queryViewsLog = {
        enabled = true
      }
    }
  })
}

# Example: ClickHouse System Metrics DataIntegration
resource "groundcover_dataintegration" "clickhouse_system_metrics_example" {
  type = "clickhousescrape"
  config = jsonencode({
    version        = 1
    enabled        = true
    name           = "clickhouse-system-metrics-config"
    scheme         = "https"
    metricsPath    = "/metrics"
    scrapeInterval = 30000000000
    scrapeTimeout  = 10000000000

    staticTargets = [
      "clickhouse-target.example.com:9090"
    ]

    metricsRelabels = {
      # List of regex of metrics to keep. All other metrics will be dropped.
      keepRegex = [
        "[*]cpu[*]"
      ]

      # List of regex of metrics to drop
      dropRegex = [
        "DB1[*]"
      ]
      raw = <<-EOT
# additional relabeling rules that can be applied such as adding a prefix
  - action: labelmap
    replacement: "groundcover_$1"
EOT
    }

    labelSettings = {
      extraLabels = {
        env = "prod"
      }
    }

    authentication = {
      basicAuth = {
        username = "clickhouse-user"
      }
    }
  })
  credentials         = { "authentication.basicAuth.password" = var.integration_password }
  credentials_version = 1
  is_paused           = false
}

# Example: MySQL database monitoring
# Prepare the monitoring account on each instance. If you exclude its statements,
# reconnect its sessions and reapply the exclusion after a MySQL restart.
# https://docs.groundcover.com/collect-data/data-sources/mysql-database-monitoring
resource "groundcover_dataintegration" "mysql_reader" {
  type      = "mysqldbm"
  cluster   = "demo-cluster" # Cluster containing the MySQL service and Secret.
  is_paused = false

  config = jsonencode({
    version       = 1
    enabled       = true
    name          = "mysql-reader"
    host          = "mysql-replica.demo-ng.svc.cluster.local"
    secure        = false # This demo instance runs without TLS.
    interval      = "1m"
    statements    = { enabled = true }
    healthMetrics = { enabled = true }
    authentication = {
      basicAuth = {
        username = "demo_reader"
        password = "secretRef::k8s::demo-ng::mysql-reader-integration::password"
      }
    }
  })
}

# Example: PostgreSQL database monitoring
# Before applying:
# 1. Add pg_stat_statements to shared_preload_libraries and restart PostgreSQL.
# 2. Run CREATE EXTENSION IF NOT EXISTS pg_stat_statements; in the monitored database.
# 3. Run GRANT pg_monitor TO groundcover; for capability-sensitive health metrics.
# 4. Enable track_io_timing for PostgreSQL I/O timing metrics.
resource "groundcover_dataintegration" "postgresql_dbm" {
  type = "postgresqldbm"

  # Runs the integration from this groundcover cluster's integrations agent instead of the
  # backend. Required here because the password below is a secretRef::k8s:: reference, which
  # only the cluster-level agent can resolve. To run the integration in the backend instead,
  # drop `cluster` and set the password in `credentials`.
  cluster   = "production-cluster"
  is_paused = false

  config = jsonencode({
    version = 1
    enabled = true
    name    = "production-postgresql"

    host         = "postgresql.example.com"
    port         = 5432
    database     = "postgres"
    secure       = true
    skipVerify   = false
    dialTimeout  = "10s"
    queryTimeout = "30s"

    authentication = {
      basicAuth = {
        username = "postgres"

        # Refers to an existing Kubernetes secret in the cluster set above, as
        # secretRef::k8s::<namespace>::<secret-name>::<key>. Create that secret in the
        # cluster yourself.
        password = "secretRef::k8s::groundcover::groundcover-postgresql::admin-password"
      }
    }

    labelSettings = {
      extraLabels = {
        environment = "production"
        team        = "database-platform"
      }
    }

    # Built-in health metrics are Prometheus metrics. Groups that are not
    # supported by the server version, settings, grants, or current
    # primary/standby role are gated automatically.
    interval        = "1m"
    ignoreDatabases = ["template0", "template1", "rdsadmin", "azure_maintenance", "cloudsqladmin", "alloydbadmin", "alloydbmetadata"]
    healthMetrics = {
      enabled = true
      groups = {
        connections   = { enabled = true }
        replication   = { enabled = true }
        standby       = { enabled = true }
        databaseStats = { enabled = true }
        wraparound    = { enabled = true }
        databaseSize  = { enabled = true }
        conflicts     = { enabled = true }
        checkpoints   = { enabled = true }
        wal           = { enabled = true }
        archiver      = { enabled = true }
        io            = { enabled = true }
        instance      = { enabled = true }
        locks         = { enabled = true }
      }
    }

    # pg_stat_statements rows are collected as traces, independently of health metrics.
    tables = {
      pgStatStatements = {
        enabled       = true
        filterInserts = false
        maxQueries    = 200
      }
    }
  })
}

# Example: PostgreSQL System Metrics DataIntegration
resource "groundcover_dataintegration" "postgresql_system_metrics_example" {
  type = "postgresscrape"
  config = jsonencode({
    version        = 1
    enabled        = true
    name           = "postgresql-system-metrics-config"
    scheme         = "https"
    metricsPath    = "/metrics"
    scrapeInterval = 30000000000
    scrapeTimeout  = 10000000000

    staticTargets = [
      "postgresql-target.example.com:9090"
    ]

    metricsRelabels = {
      # List of regex of metrics to keep. All other metrics will be dropped.
      keepRegex = [
        "[*]cpu[*]"
      ]

      # List of regex of metrics to drop
      dropRegex = [
        "DB1[*]"
      ]
      raw = <<-EOT
# additional relabeling rules that can be applied such as adding a prefix
  - action: labelmap
    replacement: "groundcover_$1"
EOT
    }

    labelSettings = {
      extraLabels = {
        env = "prod"
      }
    }

    authentication = {
      basicAuth = {
        username = "postgresql-user"
      }
    }
  })
  credentials         = { "authentication.basicAuth.password" = var.integration_password }
  credentials_version = 1
  is_paused           = false
}

# Example: Confluent Cloud
# Scrapes the Confluent Cloud Metrics API export endpoint. groundcover derives the endpoint
# itself, so metricsPath, staticTargets and httpDiscovery must not be set - a config that sets
# any of them is rejected. scheme may be omitted or set to "https"; any other value is rejected.
# Authentication is required: a Confluent Cloud API key as the username and its secret as
# the password.
resource "groundcover_dataintegration" "confluent_example" {
  type = "confluentscrape"

  config = jsonencode({
    version = 1
    enabled = true
    name    = "Confluent Cloud example"

    exporters = ["prometheus"]

    # Defaults are 1m / 30s when omitted. Durations are numeric (nanoseconds).
    scrapeInterval = 60000000000
    scrapeTimeout  = 30000000000

    # At least one Kafka cluster is required. Each id must carry its resource prefix:
    #   kafkaResourceIds       - "lkc-"
    #   connectorResourceIds   - "lcc-"
    #   computePoolResourceIds - "lfcp-"
    kafkaResourceIds       = ["lkc-abc123"]
    connectorResourceIds   = ["lcc-def456"]
    computePoolResourceIds = ["lfcp-ghi789"]

    authentication = {
      basicAuth = {
        username = "CONFLUENT_API_KEY"
      }
    }

    labelSettings = {
      extraLabels = { env = "prod" }
    }
  })
  credentials         = { "authentication.basicAuth.password" = var.integration_password }
  credentials_version = 1
  is_paused           = false
}

# Example: AWS Cost and Usage Report (CUR 2.0)
# Point this at the S3 bucket holding the CUR 2.0 data export and the IAM role
# groundcover assumes to read it. Create both with the aws_cost_reports_sink
# stack (bucket + BCM data export + reader role), then wire its outputs here:
#   sourceBucket = the export's S3 bucket name
#   sourcePrefix = export_path_prefix output
#   roleArn      = role_arn output
resource "groundcover_dataintegration" "aws_cur_example" {
  type = "awscur"
  config = jsonencode({
    name    = "aws-cur"
    version = 1
    enabled = true

    # Base region for the AWS clients; sourceRegion falls back to this
    region = "us-east-1"

    # S3 bucket names are globally unique across all of AWS, so replace this with
    # your own. The placeholder matches the name the stack derives when you don't
    # pass one (groundcover-cur-integration-<account-id>), with the same fake
    # account ID as the roleArn below.
    sourceBucket = "groundcover-cur-integration-123456789012"

    # Region of sourceBucket — only needed when it differs from region. The CUR
    # export bucket must be us-east-1 (AWS Data Exports only delivers there), so
    # keep this pinned even if you point region at your own home region.
    sourceRegion = "us-east-1"

    # Prefix the export writes under, and the only keys this integration reads
    sourcePrefix = "groundcover-cur-integration"

    # Role groundcover assumes to read the CUR objects.
    # stsRegion is required whenever roleArn is set.
    roleArn   = "arn:aws:iam::123456789012:role/groundcover-cur-integration-reader"
    stsRegion = "us-east-1"

    # Optional - how far back billing periods are processed. Defaults to 12 months.
    maxBillingPeriodMonths = 12

    labelSettings = {
      extraLabels = { env = "prod" }
    }
  })
  is_paused = false
}

# Output the data integration IDs for reference
output "aws_dataintegration_id" {
  description = "The ID of the AWS data integration"
  value       = groundcover_dataintegration.aws_example.id
}

output "cloudwatch_dataintegration_id" {
  description = "The ID of the CloudWatch data integration"
  value       = groundcover_dataintegration.cloudwatch_example.id
}

output "gcpmetrics_dataintegration_id" {
  description = "The ID of the GCP Metrics data integration"
  value       = groundcover_dataintegration.gcp_example.id
}

output "azuremetrics_dataintegration_id" {
  description = "The ID of the Azure Metrics data integration"
  value       = groundcover_dataintegration.azure_example.id
}

output "prometheus_static_dataintegration_id" {
  description = "The ID of the Prometheus Static Targets data integration"
  value       = groundcover_dataintegration.prometheus_static_example.id
}

output "prometheus_discovery_dataintegration_id" {
  description = "The ID of the Prometheus Target Discovery data integration"
  value       = groundcover_dataintegration.prometheus_discovery_example.id
}

output "mongodb_atlas_dataintegration_id" {
  description = "The ID of the MongoDB Atlas data integration"
  value       = groundcover_dataintegration.mongodb_atlas_example.id
}

output "rabbitmq_dataintegration_id" {
  description = "The ID of the RabbitMQ data integration"
  value       = groundcover_dataintegration.rabbitmq_example.id
}

output "rediscloud_dataintegration_id" {
  description = "The ID of the Redis Cloud data integration"
  value       = groundcover_dataintegration.rediscloud_example.id
}

output "clickhouse_dbm_dataintegration_id" {
  description = "The ID of the ClickHouse database-monitoring data integration"
  value       = groundcover_dataintegration.clickhouse_dbm.id
}

output "clickhouse_system_metrics_dataintegration_id" {
  description = "The ID of the ClickHouse System Metrics data integration"
  value       = groundcover_dataintegration.clickhouse_system_metrics_example.id
}

output "postgresql_dbm_dataintegration_id" {
  description = "The ID of the PostgreSQL database-monitoring data integration"
  value       = groundcover_dataintegration.postgresql_dbm.id
}

output "postgresql_system_metrics_dataintegration_id" {
  description = "The ID of the PostgreSQL System Metrics data integration"
  value       = groundcover_dataintegration.postgresql_system_metrics_example.id
}

output "azure_storage_dataintegration_id" {
  description = "The ID of the Azure Metrics by resource type data integration"
  value       = groundcover_dataintegration.azure_storage_example.id
}

output "confluent_dataintegration_id" {
  description = "The ID of the Confluent Cloud data integration"
  value       = groundcover_dataintegration.confluent_example.id
}

output "aws_cur_dataintegration_id" {
  description = "The ID of the AWS Cost and Usage Report data integration"
  value       = groundcover_dataintegration.aws_cur_example.id
}
