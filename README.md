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
  address = "http://127.0.0.1:4646"  # default
  token   = ""                        # ACL token
  region  = ""
  timeout = 30                        # seconds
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
| `timeout` | int | `30` | HTTP timeout in seconds |
| `tls.ca_file` | string | — | CA certificate path |
| `tls.cert_file` | string | — | Client certificate path |
| `tls.key_file` | string | — | Client private key path |
| `tls.insecure_skip_verify` | bool | `false` | Skip TLS verification |

## Tools

Tools are gated by the configured ACL token. When the plugin starts it calls
`/v1/acl/token/self` and probes each Nomad API surface; tools whose capability
is not granted by the token's policies (or inherited roles) are omitted from
`ListTools`. Management tokens expose every tool. List endpoints default to
namespace `*` so they span every namespace the token can access; pass an
explicit `namespace` argument to scope a single call.

### ACL

| Tool | Description | Gate |
|---|---|---|
| `acl_token_self` | Return the plugin's ACL token, its type, policies, and roles | `acl:read` |

### Jobs

| Tool | Description | Gate | Destructive |
|---|---|---|---|
| `jobs_list` | List jobs across every accessible namespace, optional prefix filter | `job:read` | no |
| `job_get` | Full spec and status of a job | `job:read` | no |
| `job_summary` | Task group status summary (queued/running/failed/…) | `job:read` | no |
| `job_submit` | Register or update a job from JSON spec | `job:write` | no |
| `job_stop` | Deregister a job — requires confirmation | `job:write` | yes |

### Allocations

| Tool | Description | Gate |
|---|---|---|
| `allocations_list` | List allocations across every accessible namespace, optional `job_id` filter | `alloc:read` |
| `allocation_get` | Allocation details including task states | `alloc:read` |

### Nodes

| Tool | Description | Gate |
|---|---|---|
| `nodes_list` | List client nodes, optional prefix filter | `node:read` |
| `node_get` | Node details, attributes, and metadata | `node:read` |

### Evaluations & Namespaces

| Tool | Description | Gate |
|---|---|---|
| `evaluations_list` | List scheduler evaluations across every accessible namespace, optional `job_id` filter | `eval:read` |
| `namespaces_list` | Namespaces the token can access, with descriptions, quotas, capabilities, and metadata | `namespace:any` |

### Agent & Operator

| Tool | Description | Gate |
|---|---|---|
| `agent_members` | Server members visible to the local agent | `agent:read` |
| `agent_self` | Configuration and stats of the local agent | `agent:read` |
| `operator_raft_config` | Raft configuration: servers, voting state, leader | `operator:read` |
