package nomad

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/nomad/api"
	"github.com/mwantia/forge-sdk/pkg/data"
	"github.com/mwantia/forge-sdk/pkg/plugins"
)

type NomadToolsPlugin struct {
	plugins.UnimplementedToolsPlugin
	driver *NomadDriver
}

func (p *NomadToolsPlugin) GetLifecycle() plugins.Lifecycle {
	return p.driver
}

func (p *NomadToolsPlugin) System(_ context.Context) (string, error) {
	prompt := data.NewPrompt().Section(`
HashiCorp Nomad: workload orchestration. Inspect cluster nodes, jobs, allocations, evaluations, and Raft state; submit or stop jobs. 
Use when the user asks about scheduled workloads, deployment status, why an allocation is failing, or wants to register/update a job spec.

Available tools are gated by the configured token's policies — the set you see is already filtered. Reads are cheap; job_submit and job_stop are real cluster mutations and require explicit user intent. 
Job specs must be JSON (api.Job shape), not HCL.

Workflow for "is X running?": jobs_list → job_summary (group counts) → allocations_list (which allocs and on which nodes) → allocation_get + node_get for the failing one. Only escalate to job_get when the user asks for the full spec.
	`)

	if p.driver.config.Region != "" {
		prompt.Sectionf("Default region: `%s`. Configured at the API client level — do not pass it as a per-call argument.", p.driver.config.Region)
	}
	if p.driver.config.Namespace != "" {
		prompt.Sectionf("Default namespace: `%s`. Pass it explicitly via the `namespace` argument on jobs/allocations/evaluations calls; without it, list endpoints span every accessible namespace.", p.driver.config.Namespace)
	}

	return prompt.String(), nil
}

func (p *NomadToolsPlugin) ListTools(_ context.Context, filter plugins.ListToolsFilter) (*plugins.ListToolsResponse, error) {
	tools := make([]plugins.ToolDefinition, 0, len(p.driver.enabled))

	for _, name := range p.driver.enabled {
		def, ok := FlatToolsDefinitions[name]
		if !ok {
			continue
		}

		if matchesFilter(def, filter) {
			tools = append(tools, def)
		}
	}

	return &plugins.ListToolsResponse{Tools: tools}, nil
}

func (p *NomadToolsPlugin) GetTool(_ context.Context, name string) (*plugins.ToolDefinition, error) {
	if !slices.Contains(p.driver.enabled, name) {
		return nil, fmt.Errorf("tool definition %q not found or access not permitted by token", name)
	}

	def, ok := FlatToolsDefinitions[name]
	if !ok {
		return nil, fmt.Errorf("tool definition %q not found", name)
	}
	return &def, nil
}

func (p *NomadToolsPlugin) Validate(_ context.Context, req plugins.ExecuteRequest) (*plugins.ValidateResponse, error) {
	def, ok := FlatToolsDefinitions[req.Tool]
	if !ok {
		return &plugins.ValidateResponse{
			Valid:  false,
			Errors: []string{fmt.Sprintf("unknown tool %q", req.Tool)},
		}, nil
	}

	var errs []string
	for _, r := range def.Parameters.Required {
		v := req.Args.Get(r)
		if v.IsNull() || v.StringOr("") == "" {
			errs = append(errs, fmt.Sprintf("%q is required", r))
		}
	}

	return &plugins.ValidateResponse{Valid: len(errs) == 0, Errors: errs}, nil
}

func (p *NomadToolsPlugin) Execute(ctx context.Context, req plugins.ExecuteRequest) (*plugins.ExecuteResponse, error) {
	if p.driver.client == nil {
		return &plugins.ExecuteResponse{Result: "nomad client not initialized", IsError: true}, nil
	}
	if !slices.Contains(p.driver.enabled, req.Tool) {
		return &plugins.ExecuteResponse{
			Result:  fmt.Sprintf("tool %q is not enabled for the configured token", req.Tool),
			IsError: true,
		}, nil
	}

	switch req.Tool {
	case "acl_token_self":
		return p.execACLTokenSelf(ctx, req.Args)
	case "agent_self":
		return p.execAgentSelf(ctx, req.Args)
	case "agent_members":
		return p.execAgentMembers(ctx, req.Args)
	case "nodes_list":
		return p.execNodesList(ctx, req.Args)
	case "node_get":
		return p.execNodeGet(ctx, req.Args)
	case "namespaces_list":
		return p.execNamespacesList(ctx, req.Args)
	case "jobs_list":
		return p.execJobsList(ctx, req.Args)
	case "job_get":
		return p.execJobGet(ctx, req.Args)
	case "job_summary":
		return p.execJobSummary(ctx, req.Args)
	case "job_submit":
		return p.execJobSubmit(ctx, req.Args)
	case "job_stop":
		return p.execJobStop(ctx, req.Args)
	case "allocations_list":
		return p.execAllocationsList(ctx, req.Args)
	case "allocation_get":
		return p.execAllocationGet(ctx, req.Args)
	case "evaluations_list":
		return p.execEvaluationsList(ctx, req.Args)
	case "operator_raft_config":
		return p.execOperatorRaftConfig(ctx, req.Args)
	default:
		return &plugins.ExecuteResponse{
			Result:  fmt.Sprintf("unknown tool: %s", req.Tool),
			IsError: true,
		}, nil
	}
}

func (p *NomadToolsPlugin) execACLTokenSelf(_ context.Context, _ plugins.Args) (*plugins.ExecuteResponse, error) {
	token, _, err := p.driver.client.ACLTokens().Self(nil)
	if err != nil {
		return errorResponse("acl_token_self failed: %v", err), nil
	}

	return &plugins.ExecuteResponse{
		Result: map[string]any{
			"accessor_id": token.AccessorID,
			"name":        token.Name,
			"type":        token.Type,
			"policies":    token.Policies,
			"roles":       token.Roles,
			"global":      token.Global,
			"create_time": token.CreateTime,
			"expires_at":  token.ExpirationTime,
		},
	}, nil
}

func (p *NomadToolsPlugin) execAgentSelf(_ context.Context, _ plugins.Args) (*plugins.ExecuteResponse, error) {
	self, err := p.driver.client.Agent().Self()
	if err != nil {
		return errorResponse("agent_self failed: %v", err), nil
	}

	return &plugins.ExecuteResponse{
		Result: map[string]any{
			"member": map[string]any{
				"name":   self.Member.Name,
				"addr":   self.Member.Addr,
				"port":   self.Member.Port,
				"status": self.Member.Status,
				"tags":   self.Member.Tags,
			},
			"stats": self.Stats,
		},
	}, nil
}

func (p *NomadToolsPlugin) execAgentMembers(_ context.Context, _ plugins.Args) (*plugins.ExecuteResponse, error) {
	members, err := p.driver.client.Agent().Members()
	if err != nil {
		return errorResponse("agent_members failed: %v", err), nil
	}

	type memberEntry struct {
		Name   string            `json:"name"`
		Addr   string            `json:"address"`
		Port   uint16            `json:"port"`
		Status string            `json:"status"`
		Tags   map[string]string `json:"tags,omitempty"`
	}
	entries := make([]memberEntry, 0, len(members.Members))
	for _, m := range members.Members {
		entries = append(entries, memberEntry{
			Name:   m.Name,
			Addr:   m.Addr,
			Port:   m.Port,
			Status: m.Status,
			Tags:   m.Tags,
		})
	}
	return &plugins.ExecuteResponse{
		Result: map[string]any{
			"server_name":   members.ServerName,
			"server_region": members.ServerRegion,
			"members":       entries,
			"count":         len(entries),
		},
	}, nil
}

func (p *NomadToolsPlugin) execNodesList(_ context.Context, args plugins.Args) (*plugins.ExecuteResponse, error) {
	q := &api.QueryOptions{}
	if prefix := args.Get("prefix").StringOr(""); prefix != "" {
		q.Prefix = prefix
	}

	nodes, _, err := p.driver.client.Nodes().List(q)
	if err != nil {
		return errorResponse("nodes_list failed: %v", err), nil
	}

	type nodeEntry struct {
		ID         string `json:"id"`
		Name       string `json:"name"`
		Datacenter string `json:"datacenter"`
		Status     string `json:"status"`
		Drain      bool   `json:"drain"`
		Version    string `json:"version"`
	}
	entries := make([]nodeEntry, 0, len(nodes))
	for _, n := range nodes {
		entries = append(entries, nodeEntry{
			ID:         n.ID,
			Name:       n.Name,
			Datacenter: n.Datacenter,
			Status:     n.Status,
			Drain:      n.Drain,
			Version:    n.Version,
		})
	}
	return &plugins.ExecuteResponse{Result: map[string]any{"nodes": entries, "count": len(entries)}}, nil
}

func (p *NomadToolsPlugin) execNodeGet(_ context.Context, args plugins.Args) (*plugins.ExecuteResponse, error) {
	nodeID := args.Get("node_id").StringOr("")
	if nodeID == "" {
		return &plugins.ExecuteResponse{Result: `"node_id" is required`, IsError: true}, nil
	}

	node, _, err := p.driver.client.Nodes().Info(nodeID, nil)
	if err != nil {
		return errorResponse("node_get failed: %v", err), nil
	}

	return &plugins.ExecuteResponse{
		Result: map[string]any{
			"id":         node.ID,
			"name":       node.Name,
			"datacenter": node.Datacenter,
			"status":     node.Status,
			"drain":      node.Drain,
			"version":    node.Attributes["nomad.version"],
			"attributes": node.Attributes,
			"meta":       node.Meta,
		},
	}, nil
}

func (p *NomadToolsPlugin) execNamespacesList(_ context.Context, _ plugins.Args) (*plugins.ExecuteResponse, error) {
	namespaces, _, err := p.driver.client.Namespaces().List(nil)
	if err != nil {
		return errorResponse("namespaces_list failed: %v", err), nil
	}

	type nsEntry struct {
		Name         string            `json:"name"`
		Description  string            `json:"description,omitempty"`
		Quota        string            `json:"quota,omitempty"`
		Capabilities any               `json:"capabilities,omitempty"`
		Meta         map[string]string `json:"meta,omitempty"`
	}
	entries := make([]nsEntry, 0, len(namespaces))
	for _, ns := range namespaces {
		entries = append(entries, nsEntry{
			Name:         ns.Name,
			Description:  ns.Description,
			Quota:        ns.Quota,
			Capabilities: ns.Capabilities,
			Meta:         ns.Meta,
		})
	}
	return &plugins.ExecuteResponse{Result: map[string]any{"namespaces": entries, "count": len(entries)}}, nil
}

func (p *NomadToolsPlugin) execJobsList(_ context.Context, args plugins.Args) (*plugins.ExecuteResponse, error) {
	q := listQueryOptions(args)
	if prefix := args.Get("prefix").StringOr(""); prefix != "" {
		q.Prefix = prefix
	}

	jobs, _, err := p.driver.client.Jobs().List(q)
	if err != nil {
		return errorResponse("jobs_list failed: %v", err), nil
	}

	type jobEntry struct {
		ID          string   `json:"id"`
		Name        string   `json:"name"`
		Type        string   `json:"type"`
		Status      string   `json:"status"`
		Namespace   string   `json:"namespace"`
		Datacenters []string `json:"datacenters"`
		Priority    int      `json:"priority"`
	}
	entries := make([]jobEntry, 0, len(jobs))
	for _, j := range jobs {
		entries = append(entries, jobEntry{
			ID:          j.ID,
			Name:        j.Name,
			Type:        j.Type,
			Status:      j.Status,
			Namespace:   j.Namespace,
			Datacenters: j.Datacenters,
			Priority:    j.Priority,
		})
	}
	return &plugins.ExecuteResponse{Result: map[string]any{"jobs": entries, "count": len(entries)}}, nil
}

func (p *NomadToolsPlugin) execJobGet(_ context.Context, args plugins.Args) (*plugins.ExecuteResponse, error) {
	jobID := args.Get("job_id").StringOr("")
	if jobID == "" {
		return &plugins.ExecuteResponse{Result: `"job_id" is required`, IsError: true}, nil
	}

	job, _, err := p.driver.client.Jobs().Info(jobID, scopedQueryOptions(args))
	if err != nil {
		return errorResponse("job_get failed: %v", err), nil
	}

	return &plugins.ExecuteResponse{Result: job}, nil
}

func (p *NomadToolsPlugin) execJobSummary(_ context.Context, args plugins.Args) (*plugins.ExecuteResponse, error) {
	jobID := args.Get("job_id").StringOr("")
	if jobID == "" {
		return &plugins.ExecuteResponse{Result: `"job_id" is required`, IsError: true}, nil
	}

	summary, _, err := p.driver.client.Jobs().Summary(jobID, scopedQueryOptions(args))
	if err != nil {
		return errorResponse("job_summary failed: %v", err), nil
	}

	type groupSummary struct {
		Queued   int `json:"queued"`
		Complete int `json:"complete"`
		Failed   int `json:"failed"`
		Running  int `json:"running"`
		Starting int `json:"starting"`
		Lost     int `json:"lost"`
		Unknown  int `json:"unknown"`
	}
	groups := make(map[string]groupSummary, len(summary.Summary))
	for name, s := range summary.Summary {
		groups[name] = groupSummary{
			Queued:   s.Queued,
			Complete: s.Complete,
			Failed:   s.Failed,
			Running:  s.Running,
			Starting: s.Starting,
			Lost:     s.Lost,
			Unknown:  s.Unknown,
		}
	}
	return &plugins.ExecuteResponse{Result: map[string]any{"job_id": summary.JobID, "groups": groups}}, nil
}

func (p *NomadToolsPlugin) execJobSubmit(_ context.Context, args plugins.Args) (*plugins.ExecuteResponse, error) {
	spec := args.Get("job_spec").StringOr("")
	if spec == "" {
		return &plugins.ExecuteResponse{Result: `"job_spec" is required`, IsError: true}, nil
	}

	var job api.Job
	if err := json.Unmarshal([]byte(spec), &job); err != nil {
		return &plugins.ExecuteResponse{Result: fmt.Sprintf("invalid job_spec JSON: %v", err), IsError: true}, nil
	}

	resp, _, err := p.driver.client.Jobs().Register(&job, nil)
	if err != nil {
		return errorResponse("job_submit failed: %v", err), nil
	}

	p.driver.log.Info("Job submitted", "job_id", job.ID, "eval_id", resp.EvalID)
	return &plugins.ExecuteResponse{Result: map[string]any{"eval_id": resp.EvalID, "warnings": resp.Warnings}}, nil
}

func (p *NomadToolsPlugin) execJobStop(_ context.Context, args plugins.Args) (*plugins.ExecuteResponse, error) {
	jobID := args.Get("job_id").StringOr("")
	if jobID == "" {
		return &plugins.ExecuteResponse{Result: `"job_id" is required`, IsError: true}, nil
	}

	purge := args.Get("purge").BoolOr(false)

	resp, _, err := p.driver.client.Jobs().Deregister(jobID, purge, scopedWriteOptions(args))
	if err != nil {
		return errorResponse("job_stop failed: %v", err), nil
	}

	p.driver.log.Info("Job stopped", "job_id", jobID, "purge", purge)
	return &plugins.ExecuteResponse{Result: map[string]any{"job_id": jobID, "eval_id": resp, "purge": purge}}, nil
}

func (p *NomadToolsPlugin) execAllocationsList(_ context.Context, args plugins.Args) (*plugins.ExecuteResponse, error) {
	q := listQueryOptions(args)

	var stubs []*api.AllocationListStub
	var err error

	if jobID := args.Get("job_id").StringOr(""); jobID != "" {
		stubs, _, err = p.driver.client.Jobs().Allocations(jobID, false, q)
	} else {
		stubs, _, err = p.driver.client.Allocations().List(q)
	}
	if err != nil {
		return errorResponse("allocations_list failed: %v", err), nil
	}

	type allocEntry struct {
		ID            string `json:"id"`
		JobID         string `json:"job_id"`
		TaskGroup     string `json:"task_group"`
		NodeID        string `json:"node_id"`
		NodeName      string `json:"node_name"`
		ClientStatus  string `json:"client_status"`
		DesiredStatus string `json:"desired_status"`
		Namespace     string `json:"namespace"`
	}
	entries := make([]allocEntry, 0, len(stubs))
	for _, a := range stubs {
		entries = append(entries, allocEntry{
			ID:            a.ID,
			JobID:         a.JobID,
			TaskGroup:     a.TaskGroup,
			NodeID:        a.NodeID,
			NodeName:      a.NodeName,
			ClientStatus:  a.ClientStatus,
			DesiredStatus: a.DesiredStatus,
			Namespace:     a.Namespace,
		})
	}
	return &plugins.ExecuteResponse{Result: map[string]any{"allocations": entries, "count": len(entries)}}, nil
}

func (p *NomadToolsPlugin) execAllocationGet(_ context.Context, args plugins.Args) (*plugins.ExecuteResponse, error) {
	allocID := args.Get("alloc_id").StringOr("")
	if allocID == "" {
		return &plugins.ExecuteResponse{Result: `"alloc_id" is required`, IsError: true}, nil
	}

	alloc, _, err := p.driver.client.Allocations().Info(allocID, nil)
	if err != nil {
		return errorResponse("allocation_get failed: %v", err), nil
	}

	type taskState struct {
		State    string `json:"state"`
		Failed   bool   `json:"failed"`
		Restarts uint64 `json:"restarts"`
	}
	tasks := make(map[string]taskState, len(alloc.TaskStates))
	for name, ts := range alloc.TaskStates {
		tasks[name] = taskState{
			State:    ts.State,
			Failed:   ts.Failed,
			Restarts: ts.Restarts,
		}
	}

	return &plugins.ExecuteResponse{
		Result: map[string]any{
			"id":             alloc.ID,
			"job_id":         alloc.JobID,
			"task_group":     alloc.TaskGroup,
			"node_id":        alloc.NodeID,
			"client_status":  alloc.ClientStatus,
			"desired_status": alloc.DesiredStatus,
			"namespace":      alloc.Namespace,
			"task_states":    tasks,
		},
	}, nil
}

func (p *NomadToolsPlugin) execEvaluationsList(_ context.Context, args plugins.Args) (*plugins.ExecuteResponse, error) {
	q := listQueryOptions(args)

	var evals []*api.Evaluation
	var err error

	if jobID := args.Get("job_id").StringOr(""); jobID != "" {
		evals, _, err = p.driver.client.Jobs().Evaluations(jobID, q)
	} else {
		evals, _, err = p.driver.client.Evaluations().List(q)
	}
	if err != nil {
		return errorResponse("evaluations_list failed: %v", err), nil
	}

	type evalEntry struct {
		ID          string `json:"id"`
		JobID       string `json:"job_id"`
		Status      string `json:"status"`
		Type        string `json:"type"`
		TriggeredBy string `json:"triggered_by"`
		Namespace   string `json:"namespace"`
	}
	entries := make([]evalEntry, 0, len(evals))
	for _, e := range evals {
		entries = append(entries, evalEntry{
			ID:          e.ID,
			JobID:       e.JobID,
			Status:      e.Status,
			Type:        e.Type,
			TriggeredBy: e.TriggeredBy,
			Namespace:   e.Namespace,
		})
	}
	return &plugins.ExecuteResponse{Result: map[string]any{"evaluations": entries, "count": len(entries)}}, nil
}

func (p *NomadToolsPlugin) execOperatorRaftConfig(_ context.Context, _ plugins.Args) (*plugins.ExecuteResponse, error) {
	cfg, err := p.driver.client.Operator().RaftGetConfiguration(nil)
	if err != nil {
		return errorResponse("operator_raft_config failed: %v", err), nil
	}

	type server struct {
		ID           string `json:"id"`
		Node         string `json:"node"`
		Address      string `json:"address"`
		Leader       bool   `json:"leader"`
		Voter        bool   `json:"voter"`
		RaftProtocol string `json:"raft_protocol"`
	}
	servers := make([]server, 0, len(cfg.Servers))
	for _, s := range cfg.Servers {
		servers = append(servers, server{
			ID:           s.ID,
			Node:         s.Node,
			Address:      s.Address,
			Leader:       s.Leader,
			Voter:        s.Voter,
			RaftProtocol: s.RaftProtocol,
		})
	}
	return &plugins.ExecuteResponse{Result: map[string]any{"index": cfg.Index, "servers": servers}}, nil
}

// listQueryOptions builds QueryOptions for list endpoints. If the caller does
// not specify a namespace, the wildcard "*" is used so list operations span
// every namespace the token can access.
func listQueryOptions(args plugins.Args) *api.QueryOptions {
	q := &api.QueryOptions{Namespace: "*"}
	if ns := args.Get("namespace").StringOr(""); ns != "" {
		q.Namespace = ns
	}
	return q
}

// scopedQueryOptions builds QueryOptions for endpoints that target a single
// object. No wildcard default — Nomad falls back to "default" when empty.
func scopedQueryOptions(args plugins.Args) *api.QueryOptions {
	q := &api.QueryOptions{}
	if ns := args.Get("namespace").StringOr(""); ns != "" {
		q.Namespace = ns
	}
	return q
}

func scopedWriteOptions(args plugins.Args) *api.WriteOptions {
	w := &api.WriteOptions{}
	if ns := args.Get("namespace").StringOr(""); ns != "" {
		w.Namespace = ns
	}
	return w
}

func errorResponse(format string, args ...any) *plugins.ExecuteResponse {
	return &plugins.ExecuteResponse{
		Result:  fmt.Sprintf(format, args...),
		IsError: true,
	}
}

func matchesFilter(def plugins.ToolDefinition, f plugins.ListToolsFilter) bool {
	if def.Deprecated && !f.Deprecated {
		return false
	}
	if f.Prefix != "" && !strings.HasPrefix(def.Name, f.Prefix) {
		return false
	}
	if len(f.Tags) > 0 {
		for _, want := range f.Tags {
			for _, have := range def.Tags {
				if have == want {
					goto tagMatched
				}
			}
		}
		return false
	tagMatched:
	}
	return true
}
