package nomad

import (
	"context"
	"strings"

	"github.com/hashicorp/go-hclog"
	"github.com/hashicorp/nomad/api"
)

// NomadCapabilitySet captures which Nomad API surfaces are reachable with the
// configured ACL token. Read capabilities are probed via lightweight GET calls.
// Write capabilities are inferred from token policy rules to avoid side
// effects. Management tokens short-circuit all gates to true.
type NomadCapabilitySet struct {
	Management   bool
	AgentRead    bool
	AgentWrite   bool
	NodeRead     bool
	NodeWrite    bool
	NamespaceAny bool
	JobRead      bool
	JobWrite     bool
	AllocRead    bool
	EvalRead     bool
	OperatorRead bool
	ACLRead      bool
}

func (c NomadCapabilitySet) Summary() string {
	var parts []string
	add := func(label string, ok bool) {
		if ok {
			parts = append(parts, label)
		}
	}

	add("management", c.Management)
	add("agent:read", c.AgentRead)
	add("agent:write", c.AgentWrite)
	add("node:read", c.NodeRead)
	add("node:write", c.NodeWrite)
	add("namespace:any", c.NamespaceAny)
	add("job:read", c.JobRead)
	add("job:write", c.JobWrite)
	add("alloc:read", c.AllocRead)
	add("eval:read", c.EvalRead)
	add("operator:read", c.OperatorRead)
	add("acl:read", c.ACLRead)

	return strings.Join(parts, ", ")
}

// ProbeCapabilities inspects the token and queries each Nomad API surface the
// plugin exposes. Management tokens get every capability. For client tokens,
// read access is probed directly and write access is inferred from attached
// policy rules.
func ProbeCapabilities(_ context.Context, client *api.Client, log hclog.Logger) NomadCapabilitySet {
	caps := NomadCapabilitySet{}

	token, _, tokenErr := client.ACLTokens().Self(nil)
	if tokenErr == nil {
		caps.ACLRead = true
		if token.Type == "management" {
			caps.Management = true
			caps.AgentRead = true
			caps.AgentWrite = true
			caps.NodeRead = true
			caps.NodeWrite = true
			caps.NamespaceAny = true
			caps.JobRead = true
			caps.JobWrite = true
			caps.AllocRead = true
			caps.EvalRead = true
			caps.OperatorRead = true
			log.Debug("capability probe", "token_type", "management")
			return caps
		}
	} else {
		log.Debug("capability probe: token self failed (ACLs may be disabled)", "err", tokenErr)
	}

	if _, err := client.Agent().Self(); err == nil {
		caps.AgentRead = true
	}
	log.Debug("capability probe", "agent:read", caps.AgentRead)

	if _, _, err := client.Nodes().List(nil); err == nil {
		caps.NodeRead = true
	}
	log.Debug("capability probe", "node:read", caps.NodeRead)

	if ns, _, err := client.Namespaces().List(nil); err == nil && len(ns) > 0 {
		caps.NamespaceAny = true
	}
	log.Debug("capability probe", "namespace:any", caps.NamespaceAny)

	if _, _, err := client.Jobs().List(wildcardNamespace()); err == nil {
		caps.JobRead = true
	}
	log.Debug("capability probe", "job:read", caps.JobRead)

	if _, _, err := client.Allocations().List(wildcardNamespace()); err == nil {
		caps.AllocRead = true
	}
	log.Debug("capability probe", "alloc:read", caps.AllocRead)

	if _, _, err := client.Evaluations().List(wildcardNamespace()); err == nil {
		caps.EvalRead = true
	}
	log.Debug("capability probe", "eval:read", caps.EvalRead)

	if _, err := client.Operator().RaftGetConfiguration(nil); err == nil {
		caps.OperatorRead = true
	}
	log.Debug("capability probe", "operator:read", caps.OperatorRead)

	if token != nil {
		caps = InferWriteFromPolicies(client, token, caps, log)
	}

	return caps
}

// InferWriteFromPolicies reads each policy and ACL role attached to the token
// and derives write capabilities from the HCL rule strings.
func InferWriteFromPolicies(client *api.Client, token *api.ACLToken, caps NomadCapabilitySet, log hclog.Logger) NomadCapabilitySet {
	policyNames := make([]string, 0, len(token.Policies))
	policyNames = append(policyNames, token.Policies...)

	for _, roleLink := range token.Roles {
		role, _, err := client.ACLRoles().Get(roleLink.ID, nil)
		if err != nil {
			log.Warn("capability probe: failed to read role", "role_id", roleLink.ID, "err", err)
			continue
		}
		for _, p := range role.Policies {
			policyNames = append(policyNames, p.Name)
		}
	}

	for _, name := range policyNames {
		policy, _, err := client.ACLPolicies().Info(name, nil)
		if err != nil {
			log.Warn("capability probe: failed to read policy", "policy", name, "err", err)
			continue
		}
		rules := policy.Rules

		if !caps.AgentWrite && HasWritePermission(rules, "agent") {
			caps.AgentWrite = true
			log.Debug("capability probe", "agent:write", true, "policy", policy.Name)
		}
		if !caps.NodeWrite && HasWritePermission(rules, "node") {
			caps.NodeWrite = true
			log.Debug("capability probe", "node:write", true, "policy", policy.Name)
		}
		if !caps.JobWrite && (HasWritePermission(rules, "namespace") || HasNamespaceCapability(rules, "submit-job")) {
			caps.JobWrite = true
			log.Debug("capability probe", "job:write", true, "policy", policy.Name)
		}
	}
	return caps
}

// HasWritePermission reports whether the Nomad ACL HCL rules string grants
// write access to the named resource. It handles both inline assignments
// (e.g. agent = "write") and block-style rules
// (e.g. namespace "default" { policy = "write" }).
func HasWritePermission(rules, resource string) bool {
	rest := rules
	for {
		i := strings.Index(rest, resource)
		if i < 0 {
			break
		}
		segment := rest[i:]

		end := len(segment)
		if close := strings.IndexByte(segment, '}'); close >= 0 && close < end {
			end = close + 1
		} else if nl := strings.IndexByte(segment, '\n'); nl >= 0 && nl < end {
			end = nl + 1
		}

		if strings.Contains(segment[:end], `"write"`) {
			return true
		}
		rest = rest[i+len(resource):]
	}
	return false
}

// HasNamespaceCapability reports whether any namespace block in the rules
// grants the named fine-grained capability (e.g. "submit-job", "dispatch-job").
func HasNamespaceCapability(rules, capability string) bool {
	quoted := `"` + capability + `"`
	rest := rules
	for {
		i := strings.Index(rest, "capabilities")
		if i < 0 {
			break
		}
		segment := rest[i:]
		end := len(segment)
		if close := strings.IndexByte(segment, ']'); close >= 0 && close < end {
			end = close + 1
		}
		if strings.Contains(segment[:end], quoted) {
			return true
		}
		rest = rest[i+len("capabilities"):]
	}
	return false
}

// BuildEnabledTools returns the names of tools the configured token may use.
func BuildEnabledTools(caps NomadCapabilitySet) []string {
	tools := make([]string, 0)

	for _, category := range ToolDefinitionsCategory {
		for name, tool := range category.Tools {
			var check func(NomadCapabilitySet) bool

			if tool.Annotations.ReadOnly {
				check = category.Read
			} else {
				check = category.Write
			}
			if check != nil && check(caps) {
				tools = append(tools, name)
			}
		}
	}

	return tools
}

func wildcardNamespace() *api.QueryOptions {
	return &api.QueryOptions{Namespace: "*"}
}
