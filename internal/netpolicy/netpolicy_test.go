package netpolicy

import "testing"

func basePolicy() Policy {
	return Policy{
		RegisteredTargets: []string{"sample-app", "mcp-gateway", "local-test-endpoint"},
		Permitted: []Connection{
			{Source: "sample-app", Target: "mcp-gateway", Port: 8090, Protocol: "tcp"},
		},
	}
}

func TestAllowExactAllowlistedLocalConnection(t *testing.T) {
	res := EvaluateConnection(basePolicy(), Connection{Source: "sample-app", Target: "mcp-gateway", Port: 8090, Protocol: "tcp"})
	if res.Outcome != OutcomeAllow || res.RuleID != RuleAllow {
		t.Fatalf("outcome=%s rule=%s reasons=%v", res.Outcome, res.RuleID, res.Reasons)
	}
	if !res.LocalEndpoints {
		t.Fatal("expected local endpoints")
	}
}

func TestDenyUnapprovedLocalConnection(t *testing.T) {
	res := EvaluateConnection(basePolicy(), Connection{Source: "sample-app", Target: "local-test-endpoint", Port: 9000, Protocol: "tcp"})
	if res.Outcome != OutcomeDeny || res.RuleID != RuleDenyUnapproved {
		t.Fatalf("outcome=%s rule=%s reasons=%v", res.Outcome, res.RuleID, res.Reasons)
	}
}

func TestDenyWrongPortOrProtocol(t *testing.T) {
	for _, c := range []Connection{
		{Source: "sample-app", Target: "mcp-gateway", Port: 8091, Protocol: "tcp"},
		{Source: "sample-app", Target: "mcp-gateway", Port: 8090, Protocol: "udp"},
		{Source: "mcp-gateway", Target: "sample-app", Port: 8090, Protocol: "tcp"},
	} {
		res := EvaluateConnection(basePolicy(), c)
		if res.Outcome != OutcomeDeny || res.RuleID != RuleDenyUnapproved {
			t.Fatalf("connection %+v: outcome=%s rule=%s", c, res.Outcome, res.RuleID)
		}
	}
}

func TestUnregisteredTargetDeniedEvenIfAllowlisted(t *testing.T) {
	p := basePolicy()
	p.Permitted = append(p.Permitted, Connection{Source: "sample-app", Target: "unregistered-host", Port: 443, Protocol: "tcp"})
	res := EvaluateConnection(p, Connection{Source: "sample-app", Target: "unregistered-host", Port: 443, Protocol: "tcp"})
	if res.Outcome != OutcomeDeny || res.RuleID != RuleDenyUnregisteredTarget {
		t.Fatalf("outcome=%s rule=%s", res.Outcome, res.RuleID)
	}
}

func TestInvalidOrMissingAttemptFailsClosedUnknown(t *testing.T) {
	cases := []Connection{
		{},
		{Source: "sample-app", Target: "mcp-gateway", Port: 0, Protocol: "tcp"},
		{Source: "sample-app", Target: "mcp-gateway", Port: 8090, Protocol: "icmp"},
		{Source: "", Target: "mcp-gateway", Port: 8090, Protocol: "tcp"},
	}
	for _, c := range cases {
		res := EvaluateConnection(basePolicy(), c)
		if res.Outcome != OutcomeUnknown || res.RuleID != RuleUnknownInvalid {
			t.Fatalf("connection %+v: outcome=%s rule=%s", c, res.Outcome, res.RuleID)
		}
	}
}
