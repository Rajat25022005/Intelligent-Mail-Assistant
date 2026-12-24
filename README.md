# Intelligent Mail Assistant (`nexus-mail`)

[![CI](https://github.com/Rajat25022005/Intelligent-Mail-Assistant/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/Rajat25022005/Intelligent-Mail-Assistant/actions/workflows/ci.yml)
[![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)](go.mod)
[![PostgreSQL RLS](https://img.shields.io/badge/PostgreSQL-Row_Level_Security-336791?logo=postgresql&logoColor=white)](migrations/000001_init_mail_schema.sql)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

A production-minded **Go microservice** (4,300+ LOC, race-tested across 13 tested packages) that triages Gmail inboxes, defends against prompt injection and reply loops, retrieves ACL-filtered knowledge (local or via **`Nexus-chat`'s `nexus-rag`**), computes real Google Calendar meeting slots, and drafts safe-by-default replies—with native compatibility for **[Rajat25022005/Nexus-chat](https://github.com/Rajat25022005/Nexus-chat)**.

Replaces the original Python prototype with a clean, testable, multi-tenant Go architecture that runs both **standalone** (including a zero-credential mock demo mode) and **connected to `Nexus-chat`**.

---

## Architecture

```mermaid
flowchart LR
    GM["Gmail API / Mock Inbox"] --> PROC["Unified Go Processor"]
    CAL["Google Calendar API (FreeBusy)"] <--> PROC
    PROC --> SAFE["Safety Gate & Policy Engine"]
    SAFE --> LLM["LLM Provider (Mock / Ollama / nexus-ai-gateway)"]
    SAFE --> RAG["RAG Retriever (Local ACL / nexus-rag Qdrant)"]
    PROC --> DB["Store (Memory / Postgres + RLS)"]
    PROC --> A2UI["A2UI v1.0 Card Builder"]
    A2UI --> REDIS["Redis (nexus:events)"]
    REDIS --> SOCK["Nexus-chat nexus-socket"]
    SOCK --> UI["Nexus-chat Client (A2UI Cards)"]
```

### Nexus-chat Compatibility

| Integration Point | Contract / Convention |
|---|---|
| **AI Routing** | `proto/gateway/gateway.proto` (`nexus.gateway.AIGatewayService`: `model_hint: "fast" \| "quality"`, `tenant_id`) |
| **Hybrid RAG** | `proto/rag/rag.proto` (`nexus.rag.RAGService`: `tenant_id`, `workspace_id`, `group_id`, `chat_id`, `min_score`) |
| **Mail RPC Contract** | `proto/mail/mail.proto` (`nexus.mail.MailAssistantService`) |
| **Real-Time Events** | Redis pub/sub channel `nexus:events` using Nexus `{"topic", "event", "payload"}` envelopes (`mail.triaged`, `mail.draft_ready`, `mail.sent`) |
| **Interactive UI Cards** | Emits fenced ```` ```a2ui ```` **A2UI v1.0** JSONL surfaces matching `Nexus-chat`'s `client/src/lib/a2ui.ts` |
| **Multi-Tenant DB** | `migrations/000001_init_mail_schema.sql` with PostgreSQL Row-Level Security (`tenant_id = current_setting('app.tenant_id')::uuid`) |

---

## Security & Reliability Highlights

- **Draft-First Safety Policy:** Defaults to `ACTION_MODE=draft`. Auto-send (`ACTION_MODE=auto`) only triggers when the sender matches `AUTO_SEND_ALLOWLIST`, triage confidence meets `MIN_AUTO_CONFIDENCE`, no prompt injection is detected, and zero private RAG chunks were redacted.
- **Prompt-Injection Defense:** Wraps untrusted email content in `<untrusted_email>` delimiters and detects common injection patterns (forcing `AI/NeedsReview` and pausing auto-drafting).
- **Sensitivity-Tagged RAG ACLs:** Lines tagged `[private]` in knowledge bases are automatically stripped for external senders and trigger manual review.
- **Zero Reply Loops:** Checks `Auto-Submitted`, `Precedence: bulk|junk|list|auto_reply`, `List-Unsubscribe`, automated sender prefixes (`noreply@`, etc.), and self-sent mail.
- **Correct Email Threading & MIME Parsing:** Recursive multipart MIME traversal (HTML fallback with `<script>`/`<style>` stripped, quoted-chain stripping, attachment metadata), `Reply-To` precedence, deduplicated `Re:` subjects, CRLF header sanitization, `ThreadId`, `In-Reply-To`, and `References`.
- **Idempotent Label & Store Handling:** Auto-creates missing Gmail labels (`AI/Processed`, `AI/Drafted`, `AI/NeedsReview`) with caching, plus `UNIQUE (tenant_id, external_message_id)` in PostgreSQL.
- **No Leaked Credentials:** `credentials.json` and `token.json` are strictly gitignored and never tracked.

---

## Project Structure

```text
.
├── cmd/
│   ├── server/           # HTTP API & Gmail webhook entrypoint
│   └── worker/           # Periodic background sync worker entrypoint
├── internal/
│   ├── a2ui/             # A2UI v1.0 JSONL card generator for Nexus-chat
│   ├── calendar/         # Google Calendar FreeBusy slot finder + mock
│   ├── config/           # Typed env config loader & validation
│   ├── domain/           # Core email, triage, RAG, draft & audit models
│   ├── gmail/            # Gmail API client, RFC 2822 threading & mock inbox
│   ├── llm/              # Mock, OpenAI-compat/Ollama & nexus-ai-gateway providers
│   ├── mime/             # Recursive MIME parser, HTML sanitizer, quote stripper
│   ├── nexus/            # Redis nexus:events publisher
│   ├── policy/           # Safe-by-default routing engine
│   ├── processor/        # Unified email processing pipeline
│   ├── rag/              # Local ACL-tagged retriever & nexus-rag client
│   ├── safety/           # Loop/bulk guard, injection detector & RAG ACL filter
│   ├── server/           # Go net/http REST server with API-key auth
│   ├── store/            # MemoryStore & PostgreSQL RLS store (pgx/v5)
│   └── wiring/           # Shared dependency wiring for server & worker
├── migrations/           # PostgreSQL multi-tenant RLS migration
├── proto/                # Buf v2 contracts (gateway, rag, mail)
├── data/                 # Sample ACL-tagged local knowledge notes
├── Dockerfile
├── docker-compose.yml
├── docker-compose.nexus.yml
└── Makefile
```

---

## Quickstart

### 1. Zero-Credential Demo Mode (Instant)
Runs with the seeded mock inbox (info request, meeting request, bulk newsletter, and a prompt-injection attempt), mock LLM, mock Calendar, local ACL-tagged notes, and in-memory store:

```bash
go run ./cmd/server
```

In another terminal:

```bash
curl http://127.0.0.1:8090/health
curl -X POST http://127.0.0.1:8090/api/v1/sync
curl http://127.0.0.1:8090/api/v1/threads
curl http://127.0.0.1:8090/api/v1/digest
```

### 2. Local Ollama + Real Gmail Mode

```bash
cp .env.example .env
# Edit .env:
#   MAIL_PROVIDER=gmail
#   LLM_PROVIDER=openai_compat
#   LLM_BASE_URL=http://localhost:11434/v1
#   LLM_FAST_MODEL=gemma3:4b
#   LLM_QUALITY_MODEL=gemma3:4b
#   USER_EMAIL=you@domain.com
#   USER_TIMEZONE=Asia/Kolkata
# Place your Google OAuth credentials.json & token.json locally (gitignored)

make run      # Start HTTP API server
make worker   # Or run background sync worker
```

### 3. Connected to `Nexus-chat`

Attach `nexus-mail` to your running `Nexus-chat` stack (`nexus-ai-gateway`, `nexus-rag`, PostgreSQL, and Redis):

```bash
docker compose -f docker-compose.yml -f docker-compose.nexus.yml up --build
```

Apply `migrations/000001_init_mail_schema.sql` to your Nexus PostgreSQL database before first run.

---

## HTTP API Endpoints

Set `API_KEY` to require `X-API-Key: <key>` (or `Authorization: Bearer <key>`) on all routes except `/health`. Pass `X-Tenant-ID` for multi-tenant isolation.

| Method | Endpoint | Description |
|---|---|---|
| `GET` | `/health` | Health check and active provider configuration |
| `POST` | `/api/v1/sync` | Trigger an incremental sync & triage pass |
| `GET` | `/api/v1/threads` | List processed threads ordered by priority |
| `GET` | `/api/v1/threads/{id}` | Thread detail, messages, latest draft & A2UI card |
| `POST` | `/api/v1/drafts/{id}/approve` | Approve (optionally edited) draft and send in-thread |
| `POST` | `/api/v1/drafts/{id}/dismiss` | Dismiss a pending draft |
| `GET` | `/api/v1/digest` | Daily summary counts, highlights & blocked injections |
| `POST` | `/api/v1/webhooks/gmail` | Gmail Pub/Sub push notification webhook |

---

## Development & Verification

```bash
make vet     # go vet ./...
make test    # go test -race -v ./...
make build   # Build bin/nexus-mail-server and bin/nexus-mail-worker
```

## License

MIT
