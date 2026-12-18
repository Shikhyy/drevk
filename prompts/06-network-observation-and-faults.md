# Prompt 06 — Network Observation and Fault Injection

Implement the initial local network plane. Capture declared dependencies from the simulator configuration and observed connections from the controlled environment. Add fixed local allowlist policy. Integrate Toxiproxy only for registered local targets. Implement reproducible latency/connection-failure scenarios and unauthorized-egress simulation within Docker networks. Never scan arbitrary CIDRs, public IPs or production endpoints. Distinguish declared, observed, permitted and inferred connections in the graph. Add tests and an oracle.
