# Pipeline observability for multi-agent LLM pipelines and build/merge pipelines: tracing, critical-path analysis, queueing analysis

Research date: 2026-12-03. Scope: how to instrument a pipeline of LLM agent phases and test gates so a monitor can attribute latency per layer (one LLM call, phase, cycle, wave), find the critical path, and detect queueing problems such as convoys behind a serial lock.

## Q1. OpenTelemetry GenAI semantic conventions (late 2026) and how agent-observability vendors model agent traces

### Takeaway
The OTel GenAI conventions moved to their own repository, `open-telemetry/semantic-conventions-genai`. Its first standalone release is v0.1.0 (2026-11-21), and every span, metric and attribute in it still has **Development** status. Nothing is stable yet. The model is a tree: `invoke_agent` / `invoke_workflow` (an INTERNAL span) contains `gen_ai.client.inference` (one LLM call, a CLIENT span), `execute_tool` (INTERNAL) and `plan` (INTERNAL). There is a TTFT attribute and metric, called "time to first chunk", and a separate agent-duration histogram with buckets up to 86 400 s. The vendors use the same tree with their own span-kind enums: LangSmith run_type, Langfuse observation types, Datadog span kinds, Braintrust span types and OpenInference span kinds. Datadog ingests OTel GenAI v1.37+ natively.

### Cited Findings
**Location, version and stability**
- The GenAI pages on opentelemetry.io now show only a notice that the conventions "have moved to the OpenTelemetry GenAI semantic conventions repository" and that the page "is no longer maintained". — [opentelemetry.io gen-ai-spans (moved notice)](https://opentelemetry.io/docs/specs/semconv/gen-ai/gen-ai-spans/)
- The new repository is built with Weaver (`WEAVER_VERSION=v0.28.0` in versions.env). Its README lists the Schema URL as "TODO". — [semantic-conventions-genai repo](https://github.com/open-telemetry/semantic-conventions-genai)
- The first release is **v0.1.0, published 2026-11-21**: "First standalone release of the GenAI semantic conventions. Lists changes since semantic-conventions v1.41.0, the last release before GenAI conventions moved to this repository. Depends on semantic-conventions v1.45.0." — [v0.1.0 release notes](https://github.com/open-telemetry/semantic-conventions-genai/releases/tag/v0.1.0)
- Every document examined (client-inference, agent spans, execute-tool, metrics, token metrics) has `**Status**: Development`, and so does every attribute row. — [client-inference.md](https://github.com/open-telemetry/semantic-conventions-genai/blob/main/docs/gen-ai/client-inference.md); [gen-ai-agent-spans.md](https://github.com/open-telemetry/semantic-conventions-genai/blob/main/docs/gen-ai/gen-ai-agent-spans.md)
- Docs in the repository: `client-inference.md`, `client-embeddings.md`, `client-invoke-agent.md`, `gen-ai-agent-spans.md`, `execute-tool.md`, `gen-ai-spans.md` (fetch_response, memory, retrieval), `gen-ai-metrics.md`, `gen-ai-token-metrics.md`, `gen-ai-events.md`, `gen-ai-exceptions.md`, `gen-ai-realtime.md`, `retrieval.md`, `mcp.md`, `a2a.md`, plus provider files (anthropic, openai, aws-bedrock, azure-ai-inference). — [docs/gen-ai directory](https://github.com/open-telemetry/semantic-conventions-genai/tree/main/docs/gen-ai)

**Breaking changes in v0.1.0 (relevant to an agent-pipeline monitor)**
- "Merge the `invoke_workflow` span into `gen_ai.invoke_agent.internal` and record workflows on `gen_ai.invoke_agent.duration`; `gen_ai.operation.name` stays `invoke_workflow`. Replace `gen_ai.workflow.name` with `gen_ai.agent.name`." — [v0.1.0 release notes](https://github.com/open-telemetry/semantic-conventions-genai/releases/tag/v0.1.0)
- "Replace the `gen_ai.client.token.usage` histogram and its `gen_ai.token.type` attribute with the `gen_ai.client.inference.operation.input_tokens` and `gen_ai.client.inference.operation.output_tokens` histograms … set `error.type` on failures. Use `0` if the response is missing or contains no token usage." — [v0.1.0 release notes](https://github.com/open-telemetry/semantic-conventions-genai/releases/tag/v0.1.0)
- Other changes: `gen_ai.usage.cache_creation.input_tokens` is renamed to `gen_ai.usage.cache_write.input_tokens`. The cache token attributes are removed from the internal `invoke_agent` span, so readers should "read cache usage from `gen_ai.client.inference` spans or the `gen_ai.client.inference.usage.*` metrics instead". `gen_ai.provider.name` is no longer required on the internal invoke_agent span. — [v0.1.0 release notes](https://github.com/open-telemetry/semantic-conventions-genai/releases/tag/v0.1.0)

**Inference span (one LLM call)**
- Span `gen_ai.client.inference`. "**Span name** SHOULD be `{gen_ai.operation.name} {gen_ai.request.model}`". "**Span kind** SHOULD be `CLIENT` and MAY be set to `INTERNAL`" (for in-process models). — [client-inference.md](https://github.com/open-telemetry/semantic-conventions-genai/blob/main/docs/gen-ai/client-inference.md)
- Key attributes: `gen_ai.operation.name` (Required; e.g. `chat`, `generate_content`), `gen_ai.provider.name`, `gen_ai.request.model` (Cond. Required), `gen_ai.response.model`, `gen_ai.response.id`, `gen_ai.response.finish_reasons`, `gen_ai.conversation.id` (Cond. Required; "session, thread"), `gen_ai.conversation.compacted` (boolean, Recommended), `gen_ai.output.type`, `gen_ai.request.stream`. — [client-inference.md](https://github.com/open-telemetry/semantic-conventions-genai/blob/main/docs/gen-ai/client-inference.md); [gen-ai-spans.md](https://github.com/open-telemetry/semantic-conventions-genai/blob/main/docs/gen-ai/gen-ai-spans.md)
- Token attributes (int): `gen_ai.usage.input_tokens`, `gen_ai.usage.output_tokens` (Recommended); `gen_ai.usage.cache_read.input_tokens`, `gen_ai.usage.cache_write.input_tokens`, `gen_ai.usage.reasoning.output_tokens`, plus `text.*`, `image.*` and `audio.*` splits ("Recommended When available and non-zero"). Content attributes are opt-in: `gen_ai.input.messages`, `gen_ai.output.messages`, and `gen_ai.output.messages_ref`, which is "An absolute URI identifying the output messages in external storage", e.g. an s3:// URI. — [client-inference.md](https://github.com/open-telemetry/semantic-conventions-genai/blob/main/docs/gen-ai/client-inference.md)
- **TTFT** is the span attribute `gen_ai.response.time_to_first_chunk` (double, seconds; "Recommended If the request was a streaming request"). Definition: "Instrumentations SHOULD measure the time from the start of the logical inference operation, before authentication and the first attempt, to when the first chunk is fully received by the client, before application processing. The measurement SHOULD include authentication, failed attempts, and retry backoff." A chunk is "a decoded provider stream event carrying new, non-empty output"; "empty start events or events carrying only usage, roles, IDs, signatures, keep-alives, progress/status updates, or end markers" are not chunks. The attribute "MUST NOT" be set if no chunk is received. — [client-inference.md](https://github.com/open-telemetry/semantic-conventions-genai/blob/main/docs/gen-ai/client-inference.md)
- Client metrics on the inference doc: `gen_ai.client.inference.duration`, `gen_ai.client.inference.time_to_first_chunk` (Histogram, `s`; "SHOULD NOT report it for non-streaming calls"), `gen_ai.client.inference.time_per_output_chunk`, the counters `gen_ai.client.inference.usage.{input_tokens, output_tokens, cache_read.input_tokens, cache_write.input_tokens, reasoning.output_tokens}` (Counter, `{token}`), and the histograms `gen_ai.client.inference.operation.{input,output}_tokens` with buckets `[1, 4, 16, 64, 256, 1024, 4096, 16384, 65536, 262144, 1048576, 4194304, 16777216, 67108864]`. — [client-inference.md](https://github.com/open-telemetry/semantic-conventions-genai/blob/main/docs/gen-ai/client-inference.md); [gen-ai-token-metrics.md](https://github.com/open-telemetry/semantic-conventions-genai/blob/main/docs/gen-ai/gen-ai-token-metrics.md)
- The input token counter counts "input (prompt) tokens used, including cached tokens". The output counter counts output tokens "including reasoning tokens". — [gen-ai-token-metrics.md](https://github.com/open-telemetry/semantic-conventions-genai/blob/main/docs/gen-ai/gen-ai-token-metrics.md)
- Older metrics in gen-ai-metrics.md: `gen_ai.client.operation.duration` and `gen_ai.server.request.duration` (buckets `[0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60]` s), `gen_ai.server.time_to_first_token` (buckets `[0.001 … 10]`), and `gen_ai.server.time_per_output_token` ("Time per output token generated after the first token", buckets `[0.001 … 1]`). — [gen-ai-metrics.md](https://github.com/open-telemetry/semantic-conventions-genai/blob/main/docs/gen-ai/gen-ai-metrics.md)

**Agent, workflow, plan and tool spans**
- `create_agent {gen_ai.agent.name}`, CLIENT kind. — [gen-ai-agent-spans.md](https://github.com/open-telemetry/semantic-conventions-genai/blob/main/docs/gen-ai/gen-ai-agent-spans.md)
- Remote agent: `gen_ai.client.invoke_agent`, span name `invoke_agent {gen_ai.agent.name}`, kind CLIENT. Attributes: `gen_ai.agent.id`, `gen_ai.agent.name`, `gen_ai.agent.description`, `gen_ai.agent.version`. The metric `gen_ai.client.invoke_agent.duration` is defined in the same doc. — [client-invoke-agent.md](https://github.com/open-telemetry/semantic-conventions-genai/blob/main/docs/gen-ai/client-invoke-agent.md)
- In-process agent: `gen_ai.invoke_agent.internal`, span name `{gen_ai.operation.name} {gen_ai.agent.name}`, kind INTERNAL. `gen_ai.operation.name` is one of the following:
  - `invoke_agent` "when an LLM drives the control flow through tool calls" (LangChain create_agent, OpenAI Agents, CrewAI Agent, ADK LlmAgent);
  - `invoke_workflow` "when the application defines the control flow" (LangGraph StateGraph, CrewAI Crew, MS Agent Framework Workflow);
  - `invoke_{framework_entrypoint}`, e.g. `invoke_runner`.

  Nested application workflows "SHOULD be reported even when nested, for example a sub-graph invoked as a node of another graph". Internal delegation details SHOULD NOT be reported. — [gen-ai-agent-spans.md](https://github.com/open-telemetry/semantic-conventions-genai/blob/main/docs/gen-ai/gen-ai-agent-spans.md)
- The plan span is named `plan {gen_ai.agent.name}`, or `plan` when no name is available, with kind INTERNAL. — [gen-ai-agent-spans.md](https://github.com/open-telemetry/semantic-conventions-genai/blob/main/docs/gen-ai/gen-ai-agent-spans.md)
- The tool span is named `execute_tool {gen_ai.tool.name}`, kind INTERNAL. `gen_ai.tool.name` is Required. Other attributes: `gen_ai.tool.call.id` (Cond. Required, "supplied by the model or provider"), `gen_ai.tool.type` (`function`, `extension`, …), `gen_ai.tool.description`, and opt-in `gen_ai.tool.call.arguments` and `gen_ai.tool.call.result`. — [execute-tool.md](https://github.com/open-telemetry/semantic-conventions-genai/blob/main/docs/gen-ai/execute-tool.md)
- Agent-level metrics:
  - `gen_ai.invoke_agent.duration` (Histogram, `s`): "The end-to-end duration of a single in-process agent, workflow, or framework entrypoint invocation, from the moment the invocation starts until it emits the last chunk of its final response or terminates with an error." Buckets: `[0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60, 120, 300, 600, 1800, 3600, 7200, 21600, 43200, 86400]`.
  - `gen_ai.invoke_agent.inference_calls` (Histogram, `{inference_call}`): the number of model calls per invocation.
  - `gen_ai.invoke_agent.tool_calls` (Histogram, `{tool_call}`).

  — [gen-ai-metrics.md](https://github.com/open-telemetry/semantic-conventions-genai/blob/main/docs/gen-ai/gen-ai-metrics.md)

**Vendor and framework trace models**
- **Datadog LLM Observability** (now branded "Agent Observability") ingests OTel traces that follow "the OpenTelemetry 1.37+ semantic conventions for generative AI or the supported OpenInference semantic conventions", without the Datadog SDK or Agent. Its docs show `OTEL_SEMCONV_STABILITY_OPT_IN=gen_ai_latest_experimental` to make frameworks such as strands-agents emit the 1.37+ format. — [Datadog OTel instrumentation](https://docs.datadoghq.com/llm_observability/instrument/otel_instrumentation/); [Datadog blog, Dec 2025](https://www.datadoghq.com/blog/llm-otel-semantic-convention/)
- **Datadog span kinds:**
  - `llm`, `workflow` ("predetermined sequence"), `agent` ("dynamic sequence where an LLM decides"), `tool`, `task` ("standalone step that doesn't call an external service"), `embedding`, `retrieval`.
  - "Only LLM, Workflow, and Agent spans can be roots."

  — [Datadog LLM Obs terms](https://docs.datadoghq.com/llm_observability/terms/)
- **LangSmith Run:**
  - Hierarchy fields: `trace_id` (= root run id), `parent_run_id`, and `dotted_order` ("hierarchical. Format: `<run_start_time>Z<run_uuid>`.`<child_run_start_time>Z<child_run_uuid>`...").
  - Timing fields: `start_time`, `end_time`, and `first_token_time` ("Time when the first token of a model output was generated", for streamed llm runs only).
  - `run_type` ∈ {chain, llm, embedding, prompt, tool, retriever, parser}.
  - Other fields: `prompt_tokens`, `completion_tokens`, `total_tokens`, `total_cost`, `status`.

  — [LangSmith run data format](https://docs.langchain.com/langsmith/run-data-format)
- **Langfuse observation types:** `event`, `span`, `generation` (model calls with token usage and cost), `agent`, `tool`, `chain`, `retriever`, `evaluator`, `embedding`, `guardrail`. You set the type with `as_type` (Python SDK 3.3.1+) or `asType` (TS SDK 4.0.0+). There is a "Graph" view for LangGraph agents. — [Langfuse observation types](https://langfuse.com/docs/observability/features/observation-types)
- **Braintrust:** `span_attributes.type` ∈ {"llm", "score", "function", "eval", "task", "tool", "review"}. "The root of a log is always a task span." For OTel input, `gen_ai.operation.name` maps to type, e.g. `chat`→`llm` and `execute_tool`→`tool`. — [Braintrust customize traces](https://braintrust.dev/docs/guides/traces/customize); [Braintrust OTel attributes](https://www.braintrust.dev/docs/integrations/sdk-integrations/opentelemetry/attributes)
- **OpenInference (Arize Phoenix):** "a semantic convention specification for AI application observability, built on OpenTelemetry". The `openinference.span.kind` attribute "classifies what an operation does (`LLM`, `AGENT`, `TOOL`, `RETRIEVER`, and so on)". "the root span typically represents an agent turn or pipeline invocation". Token counts use names such as `llm.token_count.prompt`, with "cached and reasoning token breakdowns" as first-class metrics. The spec/spans directory currently holds `llm.md`, `embedding.md` and `decision.md`. — [OpenInference spec README](https://github.com/Arize-ai/openinference/blob/main/spec/README.md)

### Inferences
- **Mapping to the evolve-loop layers.** Model each layer as follows:
  - L0, one LLM call: `gen_ai.client.inference`, carrying `gen_ai.response.time_to_first_chunk` and token and cache attributes.
  - Phase: `gen_ai.invoke_agent.internal` with `gen_ai.operation.name=invoke_agent` and `gen_ai.agent.name=<phase>`.
  - Cycle: the same span type with `gen_ai.operation.name=invoke_workflow` and `gen_ai.agent.name=<cycle name>`. This follows the v0.1.0 rule that replaces `gen_ai.workflow.name` with `gen_ai.agent.name`.
  - Wave: an outer workflow span. Concurrent cycles that run as separate processes and traces would be joined with OTel span links. That join is a design choice, not something the GenAI spec prescribes.
  - Test gates and ship steps are not GenAI operations. Emit them as ordinary INTERNAL spans, or under `execute_tool` when an agent calls them.
- **Bucket choice.** The default buckets for `gen_ai.client.operation.duration` stop at 60 s. That is too coarse for multi-minute agent CLI calls. `gen_ai.invoke_agent.duration` has buckets up to 86 400 s, so phase and cycle durations fit. For per-call latency of long calls, a monitor should either use custom bucket boundaries or record raw durations.
- **Status and churn.** Everything is Development status, and v0.1.0 already renamed attributes (cache_creation→cache_write) and dropped others (`gen_ai.client.token.usage`). A monitor that stores these names should pin the convention version, for example by recording the schema or version on each record, and keep a rename map.
- **TTFT boundaries.** The definition includes auth, retries and backoff ("logical operation"). It therefore measures client-observed queueing plus provider latency, not pure model prefill. To separate provider rate-limit backoff from model latency, record retry count and backoff as separate attributes or events.

### Gaps
- No primary source was fetched for the **OpenLLMetry/Traceloop** span model (e.g. its workflow/task/agent/tool decorators and span-kind attribute). It is not verified here.
- The full **OpenInference span-kind enum** and its token attribute list beyond `llm.token_count.prompt` were not retrieved: the `general/span-kinds.md` file was not read, and the old `semantic_conventions.md` path now returns 404.
- The **OTEL_SEMCONV_STABILITY_OPT_IN** value is confirmed only through Datadog's docs (`gen_ai_latest_experimental`). It was not found in the new repository's span docs.
- No stability roadmap or date for "Stable" GenAI conventions was found.
- The bucket boundaries for `gen_ai.invoke_agent.inference_calls` and `tool_calls` were not captured.

## Q2. Critical-path analysis on distributed traces and on build graphs

### Takeaway
The standard trace algorithm is Uber's CRISP (USENIX ATC '22). Start at the root, take the **last-finishing child (LFC)** as fully critical, recurse into it, and walk backward to the child that ends just before the LFC starts ("happensBefore"). Gaps go to the parent as **exclusive** time. Clock skew is handled with a 1 ms overlap tolerance plus truncate or drop rules. Aggregate the paths across traces by percentile (P50/P95/P99) as heat maps and differential flame graphs. Jaeger UI and Grafana's trace view implement this algorithm. Bazel's JSON trace profile has a built-in "Critical Path" row. Develocity build scans focus on the timeline and on comparing scans to find cache misses.

### Cited Findings
**CRISP (Uber, USENIX ATC 2022)**
- Definition: the critical path is "a maximal-weight path from S to F" in the task DAG. "G may contain more than one critical path." — [CRISP paper, ATC'22](https://www.usenix.org/conference/atc22/presentation/zhang-zhizhou) ([PDF](https://sites.cs.ucsb.edu/~sherwood/pubs/ATC-22-CRISP.pdf))
- Algorithm, from Listing 1:
  ```
  def CP(root):
    path = [root]
    if len(root.child) == 0: return path
    children = sortDescendingByEndTime(root.children)
    lfc = children[0]
    path.extend(CP(lfc))
    for c in children[1:]:
      if happensBefore(c, lfc):
        path.extend(CP(c)); lfc = c
    return path
  ```
  "The entirety of LFC is on the critical path… we ignore all children spans of R that may start or end in the time intervening between the start and the end of LFC… Time not attributed to any child of R is attributed to the root span itself." — [CRISP PDF](https://sites.cs.ucsb.edu/~sherwood/pubs/ATC-22-CRISP.pdf)
- Metrics: the "exclusive" time on a critical-path node "does not include the time spent in a node's callees". The "inclusive" time "is the total wall clock time from the start to the end of the RPC". — [CRISP PDF](https://sites.cs.ucsb.edu/~sherwood/pubs/ATC-22-CRISP.pdf)
- Why the walk infers the last child: "Traditionally, the computation of the critical path depends on the last returned child… In Jaeger traces, the last arriving child information is not directly recorded in the parent span… the last arriver needs to be inferred using the span end time for each child, which will be based on each child's local clock." — [CRISP PDF](https://sites.cs.ucsb.edu/~sherwood/pubs/ATC-22-CRISP.pdf)
- Clock skew:
  - Over 118K traces of two sequential RPCs, "More than 50% of samples show an overlap. The P50 overlap is 204µs and the maximum overlap is 1696µs."
  - Relaxed happensBefore: A_end − threshold < B_start, and no other sibling may start or end in the overlap. "The threshold is set to 1ms."
  - A child that starts before its parent is truncated to the parent's start. A child that ends after its parent is truncated to the parent's end. A child entirely outside its parent has its subtree dropped.
  - "The total time truncation over millions of traces was under 5%."

  — [CRISP PDF](https://sites.cs.ucsb.edu/~sherwood/pubs/ATC-22-CRISP.pdf)
- Aggregation and sampling:
  - Flame graphs per percentile (P50, P95, P99), and differential flame graphs ("Red colors indicate the growth from P50 critical paths to P95 critical paths").
  - Heat maps in which "Each cell… represents the exclusive time on the critical path", sorted by the P50 exclusive time.
  - "the attribution of the top 20 services on the critical path, whether for 10K or 100K samples, was essentially the same as the one produced from 1M traces."

  — [CRISP PDF](https://sites.cs.ucsb.edu/~sherwood/pubs/ATC-22-CRISP.pdf)
- Scale and impact:
  - ~40K endpoints, ~200 GB of traces per day, ~18 million spans in ~256 CPU-hours per day.
  - Five latency bugs found. A "1.5× tail latency lengthening due to hardware choice" was identified.
  - Critical-path-based anomaly detection cut false alerts by 50%, with "up to 27.77× speedup in training, up to 66.85× speed up in inference".
  - Critical paths average 33 RPCs. Unique endpoints on the critical path are an order of magnitude fewer than in the whole trace (max 140 vs 1400).
  - Caveat: "Once the exposed latency on the critical path is eliminated, a new critical path may emerge which necessitates the need for an iterative profiling and optimization approach."

  — [CRISP PDF](https://sites.cs.ucsb.edu/~sherwood/pubs/ATC-22-CRISP.pdf)
- Uber's blog states the practical consequence: speeding up an operation that is off the critical path ("OperationB") "has zero impact on speeding OperationX". — [Uber CRISP blog](https://www.uber.com/en-IL/blog/crisp-critical-path-analysis-for-microservice-architectures)

**Jaeger and Grafana implementations**
- jaeger-ui PR #1975 adds `computeCriticalPath`. Its doc comment says it "begins with the top-level span and iterates through the last finishing children (LFCs)… recursively computes the critical path for each LFC span… walks backward and picks another child that finished just before the LFC's start". Gaps between a child's end and the boundary are attributed to the current span (self time). The code imports `sanitizeOverFlowingChildren` for clock-skew overflow. — [jaeger-ui PR #1975](https://github.com/jaegertracing/jaeger-ui/pull/1975)
- In Grafana's trace view, the span duration bar shows a darker segment when "the span lies on the trace's critical path, following the CRISP algorithm". There is also a "Show critical path only" filter. — [Grafana trace integration docs](https://grafana.com/docs/grafana/v13.3/explore/trace-integration/)

**Build graphs**
- Bazel writes `command-$INVOCATION_ID.profile.gz` by default (Chrome trace JSON; `--generate_json_trace_profile`, `--profile`, `--noslim_profile`). It keeps the last 5 profiles (`--profiles_to_retain`). "The Critical Path row shows one block per action on the critical path, the chain of actions that determines total build time." The "Action count" row shows in-flight actions, which "should reach the `--jobs` value" in clean builds. Advice from the doc:
  - Focus on slow actions on the critical path.
  - Look for unusual non-`PROCESS_TIME` durations such as `REMOTE_SETUP` or `FETCH`.
  - "A few busy threads while the rest wait" points to a serialization problem.
  - EngFlow's Bazel Invocation Analyzer gives automated advice.

  — [Bazel JSON trace profile](https://bazel.build/advanced/performance/json-trace-profile)
- Bazel docs also note that the profile's Critical Path row is "a focused view, not a full explanation of elapsed time": loading, analysis and fetching can still add wall time. (This is from a version-specific page, seen via a search snippet.) — [Bazel JSON trace profile (versioned docs)](https://bazel.build/versions/7.6.1/advanced/performance/json-trace-profile)
- Gradle/Develocity cache-miss method: "locate the first cacheable task which was executed and continue investigating from there… from the timeline view in a Build Scan". Build Scan Comparison "shows differences in the task inputs and dependency trees between builds, so you can identify the cause of a cache miss". — [Gradle build cache debugging](https://docs.gradle.org/current/userguide/build_cache_debugging.html)
- The Develocity 2026.2 "Build Caching Optimizer" agent skill "uses Build Scan data to find the tasks or goals that miss the Build Cache, traces each miss to its root cause, applies a fix, and verifies the result". — [Develocity Build Caching Optimizer](https://docs.gradle.com/develocity/2026.2/integrations/agentic-ai/skills/develocity-build-caching-optimizer/)

### Inferences
- **Fit to the evolve-loop.** A cycle's phases (scout → build → audit → ship) form a mostly serial chain, so nearly the whole cycle is on its critical path. The useful CRISP signal is *exclusive* time per phase, i.e. time not covered by any child LLM call or gate span. That exclusive time is orchestration overhead, waiting, or lock wait. At the wave level, the cycles run concurrently. The wave's critical path is the last-finishing cycle, then whatever serial step it waited on before that (e.g. the ship/merge lock). The LFC + happensBefore walk handles this structure directly.
- **Clock skew.** All spans come from one host here, so CRISP's skew fixes matter less. The truncate and drop rules are still useful guards against a child span that outlives its parent, for example an orphaned subprocess.
- **Aggregation.** Aggregate critical paths at P50 and P95 separately and diff them, as CRISP's differential flame graph does. This shows which phase grows in the tail, which is a different question from which phase is slow on average.
- **Iteration.** Expect the critical path to move after each fix, as CRISP warns. A monitor should recompute critical paths for every wave and not cache a "known bottleneck".

### Gaps
- **Facebook Canopy**, **Google Dapper follow-ups**, and Meta's critical-path work were not researched in this session. No findings from them.
- **Grafana Tempo/TraceQL** critical-path support (as distinct from Grafana's trace view panel) was not verified.
- The final merged state of jaeger-ui PR #1975 is unclear. The fetched diff showed two versions of the algorithm, and a reviewer questioned whether `childSpanIds` order is assumed.
- BuildBuddy's critical-path and timing-profile view and Develocity's "critical path" or serial-execution metrics were not confirmed from primary docs.

## Q3. Detecting queueing, convoys and lock contention; Little's law, utilization, wait vs service time, the M/M/1 knee

### Takeaway
Split every queued unit's latency into **wait (queue) time** and **service time**, then apply three tools:
- **Little's law**, L = λW: links queue length, arrival rate and time in the system.
- **The utilization law**: busy fraction ρ = λ·E[S].
- **Kingman's G/G/1 approximation**: Wq ≈ (ρ/(1−ρ))·((c_a²+c_s²)/2)·E[S].

At ρ = 0.9 with Poisson arrivals and exponential service, mean wait is **9× the service time**. Brendan Gregg's USE method treats >70% utilization as a warning and any non-zero saturation (queue length or wait) as a problem. For a mutex, utilization is hold time and saturation is the threads queued on it. Serial merge queues do not scale: Uber's own example is 1000 changes/day × 30 min ⇒ more than 20 days of turnaround for the last change. The fixes are speculation, batching, conflict-aware parallelism, and cutting variance.

### Cited Findings
- **Little's law**: "the long-term average number L of customers in a stationary system is equal to the long-term average effective arrival rate λ multiplied by the average time W that a customer spends in the system". It holds only for a stationary system with conserved flow, meaning work that enters eventually completes. — [Little's law (Wikipedia, via search)](https://en.wikipedia.org/wiki/Little%27s_law)
- **Utilization law and Little's law together**: U = X·D (utilization = throughput × service demand) and Q = λ·R are used jointly to tie utilization to queue length (from an IT performance-tuning patent, found via search). — [US patent 8832261](https://image-ppubs.uspto.gov/dirsearch-public/print/downloadPdf/8832261)
- **Kingman's formula**:
  - E[Wq] ≈ (ρ/(1−ρ)) · ((c_a² + c_s²)/2) · E[S], where c_a and c_s are the coefficients of variation of interarrival and service times.
  - From Kingman's 1961 "The single server queue in heavy traffic".
  - It is accurate near saturation and less accurate at light load.
  - Sakasegawa's approximation extends it to G/G/c.

  — [Kingman's formula](https://en.wikipedia.org/wiki/Kingman%27s_formula)
- **M/M/1/K blocking** (finite buffer K): P_block = (1−ρ)ρ^K / (1−ρ^(K+1)). Effective throughput = λ·(1 − P_block). The source applies this to a highway lane merge, but the queue formulas are standard. — [third-bit.com "Late Merge" (2026-06-03)](https://third-bit.com/2026/06/03/late-merge/)
- **USE method**:
  - Utilization is "the average time that the resource was busy servicing work".
  - Saturation is "the degree to which the resource has extra work which it can't service, often queued", "measured as the length of a wait queue, or time spent waiting on the queue".
  - "any degree of saturation can be a problem (non-zero)".
  - "High utilization (eg, beyond 70%) can begin to be a problem"; for disks, "Once their utilization is over 70%, queueing delays can become more frequent and noticeable"; "100% utilization is usually a sign of a bottleneck".
  - **Mutex locks:** "utilization may be defined as the time the lock was held; saturation by those threads queued waiting on the lock."
  - **Thread pools:** utilization is "the time threads were busy processing work".
  - Long averages hide bursts: "CPU utilization hit 100% for seconds at a time" while a tool reported five-minute averages.

  — [Brendan Gregg, USE Method](https://www.brendangregg.com/usemethod.html)
- **Merge-queue time decomposition (Mergify)**:
  - Three stages: queued (waiting for the front), testing (CI), and merging. "If most time is spent queued, batching helps. If most is spent testing, the CI suite is the bottleneck and a queue alone won't fix it."
  - Healthy targets: wait p50 < 30 min. Past 60 min at p95, "engineers start context-switching".
  - Batch success rate > 80% means batching is working; < 60% means batches are too large for the suite's failure rate. A failure rate of "a few percent is normal".
  - Alert on a stalled queue, wait above a threshold, and an elevated failure rate. Do not alert on every failed batch.
  - GitHub's native merge queue has "no built-in dashboard for throughput, wait time, or batch outcomes".

  — [Mergify queue analytics](https://mergify.com/learn/queue-analytics)
- **Uber SubmitQueue (EuroSys 2019)**:
  - A single serial queue "does not scale": with 1,000 changes/day at 30 min each, the turnaround of the last change "will be over 20 days".
  - Before SubmitQueue, the iOS mainline was green only 52% of the time.
  - With 16 concurrent, potentially conflicting changes, there is a ~40% chance of breakage.
  - SubmitQueue builds a speculation tree with predicted success probabilities. It uses logistic regression with ~100 features and 97% accuracy.
  - A conflict analyzer treats "two changes conflict if they both affect a common set of build targets".
  - It reaches turnaround within 1.2× of a perfect oracle with n changes/hour and n workers.
  - Stated future work: "small changes can currently wait behind large ones". That is a head-of-line or convoy effect.

  — [Acolyer summary of "Keeping master green at scale"](https://blog.acolyer.org/2019/04/18/keeping-master-green-at-scale/); [Uber research page](https://www.uber.com/blog/research/keeping-master-green-at-scale)
- A 2025 follow-up ("CI at Scale: Lean, Green, and Fast") reports SubmitQueue enhancements that cut CI resource usage ~53%, CPU ~44%, and **P95 wait time ~37%**. These numbers came from a search summary and were not read from the paper. — [arXiv 2501.03440](https://arxiv.org/abs/2501.03440)
- **CI/CD as M/M/c**: a 2025 arXiv paper models large-scale CI/CD pipelines with M/M/c queues for dynamic scaling and prioritization, and stresses monitoring both arrival and service-time variability (abstract-level only). — [arXiv 2504.18705](https://arxiv.org/html/2504.18705v1)
- **Queueing applied to AI-assisted work**: Bartolucci & Vivo (May 2026) argue that mean-speed metrics mislead when tasks queue for scarce human review. A "variance wedge" lets average task time fall while system delay rises, and AI errors that escape review return as rework. Under congestion, reviewers "rationally raise their risk threshold", so scrutiny drops when it matters most. AI stabilizes an overloaded workflow only above a critical AI-handled share, and only if review plus expected rework costs less attention than manual work. The abstract gives no numeric thresholds. — [arXiv 2605.27202](https://arxiv.org/abs/2605.27202)

### Inferences
These are derived from the formulas above.
- **The M/M/1 knee.** With c_a² = c_s² = 1, Kingman reduces to the exact M/M/1 result Wq = (ρ/(1−ρ))·S and W = S/(1−ρ):

  | ρ | Wq (multiples of S) |
  |---|---|
  | 0.5 | 1 |
  | 0.8 | 4 |
  | 0.9 | 9 |
  | 0.95 | 19 |
  | 0.99 | 99 |

  So a ship window or merge lock that is busy 90% of the time makes the average arrival wait ~9 service times. Going from 90% to 95% busy roughly doubles the wait. With deterministic service (c_s² = 0, M/D/1), waits are half these values: 4.5·S at ρ = 0.9. So cutting service-time variance (stable gate durations, no flaky reruns) is roughly as effective as cutting load.
- **Monitor formulas for a serial resource** (merge or ship lock). Per wave or window, compute:
  - λ = arrivals ÷ window;
  - E[S] = mean hold time;
  - ρ = Σ hold time ÷ window, i.e. the busy fraction;
  - E[Wq] = mean (acquire_ts − request_ts);
  - L_q = λ·E[Wq], checked against the observed mean number waiting, which validates the instrumentation via Little's law;
  - c_s = stdev(S)/mean(S), and the Kingman prediction to compare with the observed wait.

  When observed wait is far above the Kingman prediction, arrivals are burstier than assumed, for example all cycles of a wave finishing together. That is a convoy signature.
- **Convoy signature in traces.** Many spans request the lock within a short interval, which happens when wave-synchronized cycles all reach ship at once. The acquire timestamps then form a staircase whose step equals the hold time. Wait time grows linearly with position in line, roughly k·E[S] for the k-th waiter. The lock is ~100% busy for the burst and idle otherwise, so a long-window average ρ can look moderate while saturation is high. This is the USE-method averaging trap. Detect it with: max queue depth per burst, the ratio of wait to service time per span, the Gini or spread of arrival times within a wave, and P95 wait ÷ P50 service.
- **Instrumentation requirement.** Every gated or serialized step needs three timestamps: `requested_at` (enqueue), `acquired_at` (service start) and `released_at` (service end). Without the first two separated, wait time is hidden inside service time and Little's or Kingman's law cannot be applied. In CRISP terms, lock wait shows up as unexplained *exclusive* time on the parent phase span unless it gets its own child span (e.g. `wait ship_lock`).
- **Remedies, ranked by queueing leverage.** Reduce ρ by shortening hold time, so gates run before the lock and not inside it. Reduce c_a by staggering or jittering cycle completion. Reduce c_s by removing flaky reruns. Batch, or speculate in parallel as SubmitQueue does. Avoid head-of-line blocking by small-first ordering when independent.

### Gaps
- No primary source applied Little's law or Kingman to a merge queue with measured data. The SubmitQueue paper's P50/P95 turnaround figures are in plots, not in the text that was retrieved.
- No primary engineering source specifically on **"lock convoy" detection from traces** was retrieved. The convoy signature above is an inference from USE + Kingman + Little.
- The full text of arXiv 2504.18705 and arXiv 2605.27202 (formulas, thresholds) was not read. Only the abstracts were.

## Q4. What mature CI and build observability tools measure and report

### Takeaway
Mature tools measure the following:
- **Queue time** separately from **execution time** (Datadog CI Visibility).
- **Flaky-test impact** as pipelines failed and CI time wasted, with retries credited (Datadog Test Health).
- **Cache hit ratio** per invocation and across builds, with miss debugging (BuildBuddy, Develocity, Bitrise). Bitrise recommends tracking **p10** hit rate, not the median.
- **Critical path and in-flight action count** versus `--jobs` (Bazel profile).
- **Merge-queue throughput, p50/p95 wait, stage breakdown, batch success and failure rate** (Mergify).

### Cited Findings
- **Datadog CI Visibility:** "Queue time: Time for which a pipeline or job was in the queue before execution". CI/CD Optimization "tracks pipeline execution time, queue time, failure rates, and reliability trends across CI environments". — [Datadog CI pipelines docs](https://docs.datadoghq.com/continuous_integration/pipelines/); [Datadog CI/CD optimization blog](https://www.datadoghq.com/blog/ci-cd-optimization/)
- **Datadog Test Health:**
  - Reports "Pipelines Failed" and "Time Wasted in CI".
  - "Time Lost Due to Flaky Tests: Total duration of test sessions that failed solely due to flaky tests".
  - Breaks down flaky vs non-flaky failures.
  - The Flaky Management Explorer tracks failures caused by flaky tests, CI time lost, "pipelines saved through automatic retries", and time saved.
  - Caveat: with CI Visibility, "a failed test is only counted in these metrics if the job where the test was executed failed (not the entire pipeline)".

  — [Datadog Test Health](https://docs.datadoghq.com/tests/test_health/)
- **BuildBuddy:**
  - Cache stats: "Debug cache misses and monitor cache performance. Examine individual invocations, or track cache hit ratios across builds". There is a timing profile per build.
  - On-prem Prometheus metrics: invocation counts and durations, and cache lookup status labelled "hit" or "miss". Example queries cover success rate and median duration.
  - A hit-rate query divides `buildbuddy_cache_hits_total` by `buildbuddy_cache_requests_total` over 1 h. This query came from a third-party mirror and was not verified against the official docs.

  — [BuildBuddy UI](https://buildbuddy.io/ui); [BuildBuddy Prometheus metrics (on-prem)](https://buildbuddy.io/docs/prometheus-metrics-on-prem); [mirror of cloud metrics docs](https://www.mintlify.com/buildbuddy-io/buildbuddy/prometheus-metrics-for-cloud)
- **Bitrise build cache insights:** watch the **p10 hit rate** (worst 10% of builds), because "your median can look healthy while some builds get almost nothing from the cache". Compare against a baseline after dependency or tool upgrades. — [Bitrise build cache metrics](https://docs.bitrise.io/en/insights/available-metrics-in-insights/build-cache-metrics)
- A hit-rate drop "cannot by itself distinguish changed action identity, disabled reuse, or an incorrect cached result". A high hit rate also does not guarantee speed: that depends on "whether the saved work was on the build's critical path". — [VirtusLab Bazel book 6.2.5 "When a Cache Hit Is Slower"](https://bazel.virtuslab.com/book/6~2~5/)
- **Bazel profile:**
  - Rows: Critical Path, Action count (should reach `--jobs`), CPU usage (1 = one busy core), Main Thread phases, and Garbage Collector.
  - Watch for non-`PROCESS_TIME` phases such as `REMOTE_SETUP` and `FETCH`.

  — [Bazel JSON trace profile](https://bazel.build/advanced/performance/json-trace-profile)
- **Develocity build scans:** the timeline can be filtered by cacheability. The Performance → "Build cache" section shows "which tasks were able to be avoided by cache hits, and which missed". Build Scan Comparison diffs task inputs and dependency trees to find the cause of a miss. — [Gradle build cache debugging](https://docs.gradle.org/current/userguide/build_cache_debugging.html); [Develocity Build Caching Optimizer](https://docs.gradle.com/develocity/2026.2/integrations/agentic-ai/skills/develocity-build-caching-optimizer/)
- **Merge queue (Mergify):**
  - Throughput is PRs merged per hour, day or week; track the trend.
  - Wait time is reported as p50 and p95.
  - Also: batch success rate, failure rate, a queued/testing/merging stage breakdown, average batch size, and a per-PR event log with "bisection cost".
  - Thresholds are as given in Q3.

  — [Mergify queue analytics](https://mergify.com/learn/queue-analytics)

### Inferences
- **A minimal "gate observability" record per gate run.** Each record should hold:
  - queue_wait (requested→started), duration (started→ended), and runner CPU busy fraction;
  - outcome, plus whether a retry passed (the flake candidate);
  - cache hits and misses, with the first missed cacheable step;
  - whether the gate was on the wave critical path.

  Roll up per wave as follows:
  - P50 and P95 of queue_wait and duration;
  - flake rate = failures that passed on retry with no code change ÷ runs;
  - CI time wasted on flakes = Σ duration of failed attempts later retried green;
  - p10 cache hit rate.
- **Weigh cache misses by critical path.** Following the VirtusLab caveat, a miss matters only if the missed work sits on the critical path. A monitor should join the cache-miss list against the CRISP critical path before reporting it.
- **Where to look first.** Mergify's rule of thumb (queued-dominant → batch; testing-dominant → speed up the suite) and Bazel's "Action count below --jobs" signal both say to diagnose which stage dominates before acting.

### Gaps
- **GitHub Actions** and **Buildkite Test Engine** metric definitions (queue time, flaky detection algorithm) were not researched.
- A primary-source definition of **flake rate** (e.g. how Datadog, Develocity or Trunk classify a test as flaky) was not retrieved. The formula above is an inference.
- Develocity's Trends and Failure-analytics dashboards and BuildBuddy's "Trends" page were not read directly.
- No source gave published industry thresholds for runner CPU utilization or a target cache hit rate. Mergify's queue thresholds are the only concrete targets found.
