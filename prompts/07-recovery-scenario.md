# Prompt 07 — Recovery Scenario

Implement one local dependency-unavailability scenario. Make a primary test service unavailable and verify whether the sample application can recover using an independent approved path. Include explicit postconditions: service health, expected synthetic data digest, policy still enforced, provenance valid and no forbidden egress. Test the case where the recovery path shares the failed dependency. Oracle must return PASS, FAIL, UNKNOWN or NEEDS_HUMAN_REVIEW. Never mark recovery successful based on an LLM explanation. Add reset/replay tests.
