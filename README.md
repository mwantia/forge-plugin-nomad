# forge-plugin-nomad

Tools plugin for [HashiCorp Nomad](https://www.nomadproject.io/), exposing job lifecycle, allocation, node, and cluster operations to the Forge agent.

## Capabilities

| Capability | Supported |
|---|---|
| Tools | yes |
| Async execution | no |

## Configuration

```hcl
plugin "nomad" {
  address   = "http://127.0.0.1:4646"  # default
  token     = ""                        # ACL token
  region    = ""
  namespace = ""
  timeout   = 30                        # seconds
}
```

### TLS

```hcl
plugin "nomad" {
  address = "https://nomad.example.com:4646"

  tls {
    ca_file             = "/etc/nomad/ca.pem"
    cert_file           = "/etc/nomad/client.pem"
    key_file            = "/etc/nomad/client-key.pem"
    insecure_skip_verify = false
  }
}
```

| Field | Type | Default | Description |
|---|---|---|---|
| `address` | string | `http://127.0.0.1:4646` | Nomad server address |
| `token` | string | — | ACL token |
| `region` | string | — | Nomad region |
| `namespace` | string | — | Default namespace |
| `timeout` | int | `30` | HTTP timeout in seconds |
| `tls.ca_file` | string | — | CA certificate path |
| `tls.cert_file` | string | — | Client certificate path |
| `tls.key_file` | string | — | Client private key path |
| `tls.insecure_skip_verify` | bool | `false` | Skip TLS verification |

## Tools

### Jobs

| Tool | Description | Destructive |
|---|---|---|
| `jobs_list` | List all jobs, optional prefix filter | no |
| `job_get` | Full spec and status of a job | no |
| `job_summary` | Task group status summary (queued/running/failed/…) | no |
| `job_submit` | Register or update a job from JSON spec | no |
| `job_stop` | Deregister a job — requires confirmation | yes |

### Allocations

| Tool | Description |
|---|---|
| `allocations_list` | List allocations, optional `job_id` filter |
| `allocation_get` | Allocation details including task states |

### Nodes

| Tool | Description |
|---|---|
| `nodes_list` | List client nodes, optional prefix filter |
| `node_get` | Node details, attributes, and metadata |

### Evaluations & Cluster

| Tool | Description |
|---|---|
| `evaluations_list` | List scheduler evaluations, optional `job_id` filter |
| `namespaces_list` | List all namespaces |

### Agent

| Tool | Description |
|---|---|
| `agent_members` | Server members visible to the local agent |
| `agent_self` | Configuration and stats of the local agent |
