// Package netpolicy implements DREVK's fixed local-network allowlist policy.
// It evaluates only explicitly registered synthetic local targets and never
// scans, resolves or contacts any network endpoint.
package netpolicy

import (
	"fmt"
	"strings"
)

const (
	OutcomeAllow   = "ALLOW"
	OutcomeDeny    = "DENY"
	OutcomeUnknown = "UNKNOWN"

	RuleAllow                  = "ALLOW_LOCAL_ALLOWLISTED_CONNECTION"
	RuleDenyUnapproved         = "DENY_UNAPPROVED_LOCAL_CONNECTION"
	RuleDenyUnregisteredTarget = "DENY_UNREGISTERED_TARGET"
	RuleUnknownInvalid         = "UNKNOWN_INVALID_CONNECTION"
)

// Connection identifies one service-to-service connection tuple.
type Connection struct {
	Source   string `json:"source" yaml:"source"`
	Target   string `json:"target" yaml:"target"`
	Port     int    `json:"port" yaml:"port"`
	Protocol string `json:"protocol" yaml:"protocol"`
}

// Policy is the fixed local allowlist and inventory of registered targets.
type Policy struct {
	RegisteredTargets []string     `json:"registered_targets"`
	Permitted         []Connection `json:"permitted"`
}

// Result is the deterministic policy decision for one connection attempt.
type Result struct {
	Outcome        string   `json:"outcome"`
	RuleID         string   `json:"rule_id"`
	Reasons        []string `json:"reasons"`
	LocalEndpoints bool     `json:"local_endpoints"`
}

func validProtocol(p string) bool { return p == "tcp" || p == "udp" }

func validConnection(c Connection) bool {
	return strings.TrimSpace(c.Source) != "" && strings.TrimSpace(c.Target) != "" &&
		c.Port > 0 && c.Port <= 65535 && validProtocol(c.Protocol)
}

func registered(targets []string, id string) bool {
	for _, t := range targets {
		if t == id {
			return true
		}
	}
	return false
}

func sameConnection(a, b Connection) bool {
	return a.Source == b.Source && a.Target == b.Target && a.Port == b.Port && a.Protocol == b.Protocol
}

// EvaluateConnection applies the local allowlist to one observed attempt.
// Invalid attempts and unregistered endpoints fail closed.
func EvaluateConnection(p Policy, attempt Connection) Result {
	if !validConnection(attempt) {
		return Result{
			Outcome: OutcomeUnknown,
			RuleID:  RuleUnknownInvalid,
			Reasons: []string{"connection attempt is missing or malformed and cannot be evaluated"},
		}
	}
	res := Result{Reasons: []string{}}
	sourceLocal := registered(p.RegisteredTargets, attempt.Source)
	targetLocal := registered(p.RegisteredTargets, attempt.Target)
	res.LocalEndpoints = sourceLocal && targetLocal
	if !sourceLocal {
		res.Outcome = OutcomeDeny
		res.RuleID = RuleDenyUnregisteredTarget
		res.Reasons = append(res.Reasons, fmt.Sprintf("source %q is not a registered local target", attempt.Source))
		return res
	}
	if !targetLocal {
		res.Outcome = OutcomeDeny
		res.RuleID = RuleDenyUnregisteredTarget
		res.Reasons = append(res.Reasons, fmt.Sprintf("target %q is not a registered local target", attempt.Target))
		return res
	}
	for _, allowed := range p.Permitted {
		if !validConnection(allowed) {
			continue
		}
		if sameConnection(allowed, attempt) {
			res.Outcome = OutcomeAllow
			res.RuleID = RuleAllow
			res.Reasons = append(res.Reasons, fmt.Sprintf("%s %s:%d is on the fixed local allowlist", attempt.Protocol, attempt.Target, attempt.Port))
			return res
		}
	}
	res.Outcome = OutcomeDeny
	res.RuleID = RuleDenyUnapproved
	res.Reasons = append(res.Reasons, fmt.Sprintf("%s %s:%d is not on the fixed local allowlist", attempt.Protocol, attempt.Target, attempt.Port))
	return res
}
