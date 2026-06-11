package nomad

import (
	"maps"

	"github.com/mwantia/forge-sdk/pkg/plugins"
)

// NomadToolDefinitionCategory groups related tool definitions under a shared
// capability gate. Read and Write are separate checks so that a read-only token
// still exposes the read tools for a category while silently omitting its write
// tools. A nil check means the category has no tools of that access level.
type NomadToolDefinitionCategory struct {
	Read  func(NomadCapabilitySet) bool
	Write func(NomadCapabilitySet) bool
	Tools map[string]plugins.ToolDefinition
}

// ToolDefinitionsCategory is the single source of truth for every tool the
// nomad plugin exposes: its definition, tags, parameters, and which capability
// gate controls availability.
var ToolDefinitionsCategory = map[string]NomadToolDefinitionCategory{
	// -------------------------------------------------------------------------
	// ACL
	// -------------------------------------------------------------------------
	"acl": {
		Read: func(c NomadCapabilitySet) bool { return c.ACLRead },
		Tools: map[string]plugins.ToolDefinition{
			"acl_token_self": {
				Name:        "acl_token_self",
				Description: "Return the ACL token used by this plugin, including its type (client/management), attached policies, and roles",
				Tags:        []string{"nomad", "acl"},
				Annotations: plugins.ToolAnnotations{
					ReadOnly:   true,
					Idempotent: true,
					CostHint:   plugins.ToolCostCheap,
					System: `
Use to confirm what this integration is allowed to do. type="management" means full cluster access; type="client" means policy-restricted. 
The filtered set of available tools already reflects this — call only when the user explicitly asks about token scope.
`,
				},
				Parameters: plugins.ToolParameters{
					Type:       "object",
					Properties: map[string]plugins.ToolProperty{},
				},
			},
		},
	},
	// -------------------------------------------------------------------------
	// Agent
	// -------------------------------------------------------------------------
	"agent": {
		Read: func(c NomadCapabilitySet) bool { return c.AgentRead },
		Tools: map[string]plugins.ToolDefinition{
			"agent_self": {
				Name:        "agent_self",
				Description: "Return configuration and stats of the local Nomad agent",
				Tags:        []string{"nomad", "agent"},
				Annotations: plugins.ToolAnnotations{
					ReadOnly:   true,
					Idempotent: true,
					CostHint:   plugins.ToolCostCheap,
					System: `
Local agent introspection — the server forge is talking to, not the cluster as a whole. Use to confirm version, region, server-vs-client role, or runtime stats. 
For cluster-level questions use agent_members or operator_raft_config.
`,
				},
				Parameters: plugins.ToolParameters{
					Type:       "object",
					Properties: map[string]plugins.ToolProperty{},
				},
			},
			"agent_members": {
				Name:        "agent_members",
				Description: "List all server members visible to the Nomad agent",
				Tags:        []string{"nomad", "agent"},
				Annotations: plugins.ToolAnnotations{
					ReadOnly:   true,
					Idempotent: true,
					CostHint:   plugins.ToolCostCheap,
					System: `
Server-side gossip view. Returns Nomad servers (control plane), not client nodes — for those use nodes_list. Status field is a string ("alive", "leaving", "left", "failed"), not an integer like Consul.
`,
				},
				Parameters: plugins.ToolParameters{
					Type:       "object",
					Properties: map[string]plugins.ToolProperty{},
				},
			},
		},
	},
	// -------------------------------------------------------------------------
	// Nodes
	// -------------------------------------------------------------------------
	"node": {
		Read: func(c NomadCapabilitySet) bool { return c.NodeRead },
		Tools: map[string]plugins.ToolDefinition{
			"nodes_list": {
				Name:        "nodes_list",
				Description: "List all client nodes registered in the Nomad cluster",
				Tags:        []string{"nomad", "nodes"},
				Annotations: plugins.ToolAnnotations{
					ReadOnly:   true,
					Idempotent: true,
					CostHint:   plugins.ToolCostCheap,
					System: `
Client nodes are the workers that run allocations. Watch for status "down" or drain=true when diagnosing why allocations are pending. prefix matches against node UUID, not node name.
`,
				},
				Parameters: plugins.ToolParameters{
					Type: "object",
					Properties: map[string]plugins.ToolProperty{
						"prefix": {Type: "string", Description: "Filter nodes by ID prefix"},
					},
				},
			},
			"node_get": {
				Name:        "node_get",
				Description: "Get details of a specific Nomad client node including resources and attributes",
				Tags:        []string{"nomad", "nodes"},
				Annotations: plugins.ToolAnnotations{
					ReadOnly:   true,
					Idempotent: true,
					CostHint:   plugins.ToolCostCheap,
					System: `
Use after nodes_list when investigating one node's resources, drivers, or attributes. Attributes is a flat string map — driver readiness shows up as keys like "driver.docker" with value "1" when the driver is healthy.
`,
				},
				Parameters: plugins.ToolParameters{
					Type: "object",
					Properties: map[string]plugins.ToolProperty{
						"node_id": {Type: "string", Description: "Node ID to retrieve"},
					},
					Required: []string{"node_id"},
				},
			},
		},
	},
	// -------------------------------------------------------------------------
	// Namespaces
	// -------------------------------------------------------------------------
	"namespace": {
		Read: func(c NomadCapabilitySet) bool { return c.NamespaceAny },
		Tools: map[string]plugins.ToolDefinition{
			"namespaces_list": {
				Name:        "namespaces_list",
				Description: "List the Nomad namespaces accessible to the configured token, with descriptions, quotas, capabilities, and metadata",
				Tags:        []string{"nomad", "namespaces"},
				Annotations: plugins.ToolAnnotations{
					ReadOnly:   true,
					Idempotent: true,
					CostHint:   plugins.ToolCostCheap,
					System: `
Token-scoped — only namespaces the configured token can access are returned. Run once at the start of cross-namespace questions to know the universe, then use namespace= on jobs/allocations/evaluations calls.
`,
				},
				Parameters: plugins.ToolParameters{
					Type:       "object",
					Properties: map[string]plugins.ToolProperty{},
				},
			},
		},
	},
	// -------------------------------------------------------------------------
	// Jobs
	// -------------------------------------------------------------------------
	"job": {
		Read:  func(c NomadCapabilitySet) bool { return c.JobRead },
		Write: func(c NomadCapabilitySet) bool { return c.JobWrite },
		Tools: map[string]plugins.ToolDefinition{
			"jobs_list": {
				Name:        "jobs_list",
				Description: "List jobs registered in the Nomad cluster across every namespace the token can access",
				Tags:        []string{"nomad", "jobs"},
				Annotations: plugins.ToolAnnotations{
					ReadOnly:   true,
					Idempotent: true,
					CostHint:   plugins.ToolCostCheap,
					System: `
Defaults to namespace="*" (every accessible namespace). Pass the namespace argument when the user asks about a specific tenant or environment. 
Status values: "running", "pending", "dead". Use prefix to narrow when many jobs share a name root.
`,
				},
				Parameters: plugins.ToolParameters{
					Type: "object",
					Properties: map[string]plugins.ToolProperty{
						"namespace": {Type: "string", Description: "Limit results to a specific namespace (defaults to all accessible namespaces)"},
						"prefix":    {Type: "string", Description: "Filter jobs by ID prefix"},
					},
				},
			},
			"job_get": {
				Name:        "job_get",
				Description: "Get the full specification and status of a specific Nomad job",
				Tags:        []string{"nomad", "jobs"},
				Annotations: plugins.ToolAnnotations{
					ReadOnly:   true,
					Idempotent: true,
					CostHint:   plugins.ToolCostCheap,
					System: `
Returns the full api.Job — large payload. For "is it running?" prefer job_summary; reach for job_get only when the user wants the actual spec (task config, resources, constraints) or you need it as input for an updated job_submit.
`,
				},
				Parameters: plugins.ToolParameters{
					Type: "object",
					Properties: map[string]plugins.ToolProperty{
						"job_id":    {Type: "string", Description: "Job ID to retrieve"},
						"namespace": {Type: "string", Description: "Namespace the job belongs to"},
					},
					Required: []string{"job_id"},
				},
			},
			"job_summary": {
				Name:        "job_summary",
				Description: "Get a summary of task group statuses for a Nomad job",
				Tags:        []string{"nomad", "jobs"},
				Annotations: plugins.ToolAnnotations{
					ReadOnly:   true,
					Idempotent: true,
					CostHint:   plugins.ToolCostCheap,
					System: `
Best first call when answering "how is job X doing?". Returns counts per task group (queued/running/failed/lost/etc.) without the heavy spec. Drill into allocations_list only when the summary shows non-running counts.
`,
				},
				Parameters: plugins.ToolParameters{
					Type: "object",
					Properties: map[string]plugins.ToolProperty{
						"job_id":    {Type: "string", Description: "Job ID to summarise"},
						"namespace": {Type: "string", Description: "Namespace the job belongs to"},
					},
					Required: []string{"job_id"},
				},
			},
			"job_submit": {
				Name:        "job_submit",
				Description: "Register or update a Nomad job from a JSON job specification",
				Tags:        []string{"nomad", "jobs"},
				Annotations: plugins.ToolAnnotations{
					Idempotent: true,
					CostHint:   plugins.ToolCostModerate,
					System: `
job_spec MUST be JSON in api.Job shape — HCL is not accepted. Common mistake: pasting "job \"foo\" { ... }" HCL and expecting it to work. For updates, fetch the existing spec via job_get, mutate, and resubmit.
The returned eval_id can be tracked via evaluations_list. Confirm with the user before submitting against production.
`,
				},
				Parameters: plugins.ToolParameters{
					Type: "object",
					Properties: map[string]plugins.ToolProperty{
						"job_spec": {Type: "string", Description: "JSON-encoded Nomad job specification (api.Job struct)"},
					},
					Required: []string{"job_spec"},
				},
			},
			"job_stop": {
				Name:        "job_stop",
				Description: "Stop (deregister) a running Nomad job",
				Tags:        []string{"nomad", "jobs"},
				Annotations: plugins.ToolAnnotations{
					Destructive:          true,
					RequiresConfirmation: true,
					CostHint:             plugins.ToolCostModerate,
					System: `
purge=false (default) marks the job dead but keeps it in the state store for history; purge=true wipes it entirely and you cannot re-target it by ID afterwards. 
Default to purge=false unless the user explicitly says "delete" or "purge". Confirm before calling against production.
`,
				},
				Parameters: plugins.ToolParameters{
					Type: "object",
					Properties: map[string]plugins.ToolProperty{
						"job_id":    {Type: "string", Description: "Job ID to stop"},
						"purge":     {Type: "boolean", Description: "Permanently remove the job from the state store"},
						"namespace": {Type: "string", Description: "Namespace the job belongs to"},
					},
					Required: []string{"job_id"},
				},
			},
		},
	},
	// -------------------------------------------------------------------------
	// Allocations
	// -------------------------------------------------------------------------
	"alloc": {
		Read: func(c NomadCapabilitySet) bool { return c.AllocRead },
		Tools: map[string]plugins.ToolDefinition{
			"allocations_list": {
				Name:        "allocations_list",
				Description: "List allocations in the Nomad cluster across every namespace the token can access, optionally filtered by job",
				Tags:        []string{"nomad", "allocations"},
				Annotations: plugins.ToolAnnotations{
					ReadOnly:   true,
					Idempotent: true,
					CostHint:   plugins.ToolCostCheap,
					System: `
Always pass job_id when investigating one job — without it this lists every allocation across every namespace and is needlessly large. 
Client_status ("running", "failed", "lost", "complete") is the actual runtime state; desired_status is the scheduler intent. Mismatch between the two is the usual reason a user is asking about a job.
`,
				},
				Parameters: plugins.ToolParameters{
					Type: "object",
					Properties: map[string]plugins.ToolProperty{
						"job_id":    {Type: "string", Description: "Filter allocations to this job ID"},
						"namespace": {Type: "string", Description: "Limit results to a specific namespace (defaults to all accessible namespaces)"},
					},
				},
			},
			"allocation_get": {
				Name:        "allocation_get",
				Description: "Get details of a specific Nomad allocation including task states",
				Tags:        []string{"nomad", "allocations"},
				Annotations: plugins.ToolAnnotations{
					ReadOnly:   true,
					Idempotent: true,
					CostHint:   plugins.ToolCostCheap,
					System: `
Use after allocations_list when one alloc looks suspect. task_states shows per-task state, failed flag, and restart count — restart >0 is a strong signal the user wants to investigate. 
For container logs or stdout, this plugin does not expose them; recommend nomad CLI/UI.
`,
				},
				Parameters: plugins.ToolParameters{
					Type: "object",
					Properties: map[string]plugins.ToolProperty{
						"alloc_id": {Type: "string", Description: "Allocation ID (full or prefix)"},
					},
					Required: []string{"alloc_id"},
				},
			},
		},
	},
	// -------------------------------------------------------------------------
	// Evaluations
	// -------------------------------------------------------------------------
	"eval": {
		Read: func(c NomadCapabilitySet) bool { return c.EvalRead },
		Tools: map[string]plugins.ToolDefinition{
			"evaluations_list": {
				Name:        "evaluations_list",
				Description: "List scheduler evaluations across every namespace the token can access",
				Tags:        []string{"nomad", "evaluations"},
				Annotations: plugins.ToolAnnotations{
					ReadOnly:   true,
					Idempotent: true,
					CostHint:   plugins.ToolCostCheap,
					System: `
Evaluations are scheduler attempts to place a job. Use when "I submitted a job and nothing's running" — status="blocked" means the scheduler couldn't fit the workload (resources, constraints) and is waiting. 
Pair with job_id to scope to one job's eval history.
`,
				},
				Parameters: plugins.ToolParameters{
					Type: "object",
					Properties: map[string]plugins.ToolProperty{
						"job_id":    {Type: "string", Description: "Filter evaluations by job ID"},
						"namespace": {Type: "string", Description: "Limit results to a specific namespace (defaults to all accessible namespaces)"},
					},
				},
			},
		},
	},
	// -------------------------------------------------------------------------
	// Operator
	// -------------------------------------------------------------------------
	"operator": {
		Read: func(c NomadCapabilitySet) bool { return c.OperatorRead },
		Tools: map[string]plugins.ToolDefinition{
			"operator_raft_config": {
				Name:        "operator_raft_config",
				Description: "Return the Raft configuration for the Nomad cluster: servers, voting state, and leader",
				Tags:        []string{"nomad", "operator", "raft"},
				Annotations: plugins.ToolAnnotations{
					ReadOnly:   true,
					Idempotent: true,
					CostHint:   plugins.ToolCostCheap,
					System: `
Server-side Raft topology. Use when diagnosing control-plane health — a missing leader or non-voter where a voter is expected explains why job submissions hang. 
Nothing about workloads here; for those use jobs_list / allocations_list.
`,
				},
				Parameters: plugins.ToolParameters{
					Type:       "object",
					Properties: map[string]plugins.ToolProperty{},
				},
			},
		},
	},
}

// FlatToolsDefinitions is a pre-built index of all tool definitions for O(1)
// lookups in GetTool, Validate, and Execute. It is populated once at package
// init.
var FlatToolsDefinitions map[string]plugins.ToolDefinition

func init() {
	FlatToolsDefinitions = make(map[string]plugins.ToolDefinition)
	for _, category := range ToolDefinitionsCategory {
		maps.Copy(FlatToolsDefinitions, category.Tools)
	}
}
