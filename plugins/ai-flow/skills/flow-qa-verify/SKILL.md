---
name: flow-qa-verify
description: Check the deployed change in the QA environment against the verification map, after verify passes and the change is merged and deployed. Produces a PASS/FAIL/INCONCLUSIVE verdict per runtime criterion. Requires human approval.
disable-model-invocation: true
metadata:
  author: ai-workflow
  version: "1.0"
  scope: [root]
  auto_invoke: "Verifying a deployed change in QA"
---

This is the user-only entry point for the qa-verify phase, which runs only when `.ai-flow.json` has `qaVerify`. Coordination runs on the main thread.

Load `ai-flow:using-ai-flow`, then `ai-flow:coordinating-qa`, and follow the `qa-verify` row of its Routing table. It launches the `ai-flow:qa-verifier` agent with the Agent tool; the agent definition holds the protocol.
