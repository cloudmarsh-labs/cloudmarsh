# CloudMarsh DSH Agent

Standalone DSH agent service for the CloudMarsh Flink SQL copilot.

It runs the official DSH CLI as a long-lived ACP child process and exposes a small
HTTP/SSE bridge:

```text
CloudMarsh Go backend
  -> HTTP/SSE  POST /v1/chat
  -> dsh-agent (this service)
       -> dsh --profile acp
       -> .dsh/skills (synced from object storage)
       -> DEEPSEEK_API_KEY
```

MCP is intentionally not used in this first version. The upstream backend supplies
the job context, current SQL, selected text and schema in each request.

## Why a bridge

DSH's automation surface is ACP over stdio JSON-RPC, not HTTP. This service owns:

- spawning and supervising `dsh --profile acp`;
- one ACP connection with multiple independent sessions;
- HTTP JSON and SSE endpoints;
- per-conversation workspaces and skill installation;
- request validation and service authentication.

It does not contain the agent loop or skill loader. Those come from DSH.

## Local run

You need the DSH CLI and Node 22+.

```bash
npm install
cp .env.example .env
# edit .env
npm run dev
```

If you use the desktop DSH installation's CLI:

```bash
DSH_BIN="/Applications/DeepSeek Harness.app/Contents/Resources/runtime/cli/bin/dsh" \
DSH_AGENT_PROFILE=acp \
DSH_HOME=/tmp/lakehouse-dsh-home \
SKILLS_DIR="$PWD/skills" \
SERVICE_TOKEN=dev-token \
DEEPSEEK_API_KEY=sk-... \
npm start
```

Check:

```bash
curl -H 'Authorization: Bearer dev-token' http://127.0.0.1:8080/healthz
curl -H 'Authorization: Bearer dev-token' http://127.0.0.1:8080/v1/skills
```

## Platform API proxy

The image no longer ships `lakehouse-agent`. Credentials are mounted as files
under `LAKEHOUSE_CREDENTIALS_DIR` (default `/var/run/lakehouse/credentials`):

```text
<alias>.json   # {"alias":"data-team-read","tenantId":"...","scopes":["job:read"]}
<alias>.jwt    # raw Bearer token
```

The bridge reads these files, validates expiry, and exposes a loopback-only
proxy. The agent calls:

```bash
curl -sS http://127.0.0.1:8765/platform/jobs/<jobId> \
  -H 'X-Credential-Alias: data-team-read'
```

The proxy injects `Authorization` and `X-Tenant-ID`; the agent never sees the
token. Allowed API paths are limited to job read/logs/runs/releases/preview,
FlinkSQL plan/publish, and resource-scale plan/apply; each requires the matching
scope in the alias metadata.

## API

`POST /v1/chat`

```json
{
  "conversationId": "conv-optional",
  "message": "给这段 SQL 补一段注释，逻辑不要变",
  "context": {
    "jobId": "job-1784013376009634620",
    "jobName": "ods-mysql-sample-sync-collector-cdc",
    "currentSql": "INSERT INTO ...",
    "selectedText": "SELECT ...",
    "schema": "lakehouse.ods.orders_ods(id BIGINT, ...)",
    "notes": "flink 1.20.3"
  }
}
```

Response:

```json
{
  "conversationId": "conv-...",
  "sessionId": "acp-session-id",
  "message": "已补上注释，逻辑不变。",
  "sql": "完整 SQL",
  "warnings": [],
  "stopReason": "end_turn"
}
```

`POST /v1/chat/stream` returns SSE:

```text
event: start
data: {"ok":true}

event: delta
data: {"text":"..."}

event: done
data: {"conversationId":"...","sql":"...","warnings":[]}
```

`GET /healthz` reports readiness and the active session count. `GET /readyz` returns a minimal readiness response for container probes. These two probe endpoints are the only unauthenticated routes; every API endpoint requires:

```text
Authorization: Bearer <SERVICE_TOKEN>
```

The bridge refuses to start when `SERVICE_TOKEN` is empty. Health responses omit internal paths and credentials. Generate the token with `openssl rand -hex 32`, and put the same value in the bridge Secret and the platform backend `DSH_AGENT_SERVICE_TOKEN`.

## Skills

The bundled skill lives at:

```text
skills/flink-sql-copilot/SKILL.md
```

For each conversation, the service creates:

```text
<WORKSPACE_ROOT>/<conversationId>/.dsh/skills/flink-sql-copilot/SKILL.md
```

DSH's filesystem skill provider scans `<cwd>/.dsh/skills`, so the skill is
available to that session. Skills are copied per conversation to keep tenants
and jobs from sharing a global skill catalog.

The service can load skills from a private MinIO object using
`SKILL_ARCHIVE_PATH` (`<bucket>/<object-key>`). In K8s, `skills-default` copies
the image's bundled skills into an emptyDir; `skills-url` downloads the archive
through the internal MinIO Service before the bridge starts;
`skills-url-refresh` re-downloads the same object every
`SKILL_REFRESH_SECONDS`. If MinIO is not configured or the object is missing,
the init container falls back to the ConfigMap archive.

- `SKILL_ARCHIVE_PATH` points at a `.tar.gz` in a private MinIO bucket; the
  archive contents include the skill directories at the root.
- The MinIO read credentials are mounted from the DSH MinIO Secret.
- No public URL or SHA pin is used in this deployment path.
Skill format: a directory with `SKILL.md` and YAML frontmatter (`name`,
`description`, optional `whenToUse`). Nested `**/SKILL.md` files are not
discovered by DSH; keep one directory per skill at the root of the skills dir.

## Build and push

The service is published as a linux/amd64 image:

```bash
IMAGE_TAG=20261027-185527
docker buildx build --platform linux/amd64 \
  --provenance=false \
  -t ghcr.io/your-org/lakehouse-dsh-agent:${IMAGE_TAG} --push .
```

`deploy/k8s.yaml` pins `20261027-185527`. Use a new tag for every release and
update both image references in the manifest.

The skill archive is configured in the Secret:

```text
SKILL_ARCHIVE_PATH=lakehouse-platform-files/lakehouse-flink-skills.tar.gz
```

## Kubernetes

```bash
kubectl apply -n lakehouse -f deploy/secret.example.yaml   # replace all values first
kubectl apply -n lakehouse -f deploy/k8s.yaml
```

The manifest uses:

- `DEEPSEEK_API_KEY` from the Secret;
- `SERVICE_TOKEN` from the Secret;
- emptyDir for DSH home and workspaces (POC only; sessions do not survive pod
  replacement);
- optional `SKILL_ARCHIVE_PATH` download and refresh via internal MinIO and `mc`;
- startup/liveness probes on the authenticated `/healthz`; readiness uses `/readyz` at the container level before DSH is ready.

For production, replace the DSH home emptyDir with a PVC if sessions must survive
restarts, and split the Deployment per tenant if skill/workspace isolation is not
enough.

## Current limitations

- No MCP and no lakehouse tools. The agent can only use the context sent by the
  backend and the loaded skills; it cannot query schemas or validate SQL itself.
- Sessions are held in memory by the bridge. DSH persists its ACP session data,
  but after a bridge/pod restart a new conversation session is created.
- Permission requests from DSH's built-in tools are rejected. Do not enable
  Bash/write tools in this service until the sandbox policy is decided.
- This is a POC. Add metrics, request IDs, rate limits and a database-backed
  conversation map before exposing it to the platform.
- The bridge removes `SERVICE_TOKEN` and object-storage credentials from the DSH child env,
  but `DEEPSEEK_API_KEY` must stay in that env for the model route. Do not enable
  DSH's Bash/write tools in this container until a stronger sandbox policy exists.
