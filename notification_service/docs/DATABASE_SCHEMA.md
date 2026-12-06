# Database Schema: Notification Service

This document covers the persistence layer for the notification service. It is a companion to `NOTIFICATION_SERVICE_LLD.md`, specifically expanding on the **Distributed Systems Extension** section.

---

## Storage Technology Choices

| Data | Store | Why |
|---|---|---|
| Notification history | PostgreSQL (recent) / Cassandra (archive) | Relational for recent queries; Cassandra for high-write, time-series archive at scale |
| Templates | PostgreSQL | Low write volume, benefits from ACID and simple row updates |
| User preferences | PostgreSQL | Relational, low cardinality, needs strong consistency |
| Rate limit state | Redis | Needs sub-millisecond reads, atomic increments, and automatic TTL expiry — SQL cannot do this efficiently |

---

## PostgreSQL Tables

### `notifications`

Stores every notification sent through the system. Append-only: rows are never updated after creation except to advance `status`.

```sql
CREATE TABLE notifications (
    id              TEXT        PRIMARY KEY,
    user_id         TEXT        NOT NULL,
    channel_type    TEXT        NOT NULL
                        CHECK (channel_type IN ('EMAIL', 'SMS', 'PUSH')),
    priority        INTEGER     NOT NULL,          -- 0=LOW 1=MEDIUM 2=HIGH 3=URGENT
    template_id     TEXT        NOT NULL,
    message         TEXT        NOT NULL,          -- rendered message body
    status          TEXT        NOT NULL DEFAULT 'PENDING'
                        CHECK (status IN ('PENDING', 'SENT', 'DELIVERED', 'FAILED')),
    retry_count     INTEGER     NOT NULL DEFAULT 0,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    sent_at         TIMESTAMPTZ,                   -- set when channel accepts the send (SENT)
    delivered_at    TIMESTAMPTZ                    -- set via webhook callback (DELIVERED or FAILED)
);

-- Fetch all notifications for a user, newest first
CREATE INDEX idx_notifications_user_created
    ON notifications (user_id, created_at DESC);

-- Filter by status for monitoring dashboards (e.g. all FAILED in last hour)
CREATE INDEX idx_notifications_status_created
    ON notifications (status, created_at DESC);
```

**Status lifecycle:** `PENDING` → `SENT` → `DELIVERED` (optional, via webhook callback) or `FAILED`.

**At scale:** partition by `(user_id, month)` in Cassandra with the partition key `(user_id, bucket)` where `bucket = YYYY-MM`. This keeps per-user queries fast without full table scans.

---

### `notification_templates`

Stores the raw template strings. Variables use `{placeholder}` syntax.

```sql
CREATE TABLE notification_templates (
    id          TEXT        PRIMARY KEY,       -- e.g. 'order-shipped', 'otp-code'
    body        TEXT        NOT NULL,          -- e.g. 'Hi {name}, your order {id} shipped!'
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- PostgreSQL's DEFAULT NOW() only fires on INSERT, not UPDATE.
-- Use a trigger to keep updated_at current on every write.
CREATE OR REPLACE FUNCTION set_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_templates_updated_at
    BEFORE UPDATE ON notification_templates
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

Templates are loaded into the in-memory `template.TemplateManager` at service startup. The database is the source of truth; the in-memory store is a cache. Updates to templates require a service restart or a cache invalidation signal (e.g. a pub/sub event).

---

### `user_preferences`

One row per `(user_id, channel_type)` pair. This avoids JSON blobs and makes it easy to enable or disable a single channel per user without touching other rows.

```sql
CREATE TABLE user_preferences (
    user_id         TEXT        NOT NULL,
    channel_type    TEXT        NOT NULL
                        CHECK (channel_type IN ('EMAIL', 'SMS', 'PUSH')),
    is_enabled      BOOLEAN     NOT NULL DEFAULT TRUE,
    opted_in_types  TEXT[]      NOT NULL DEFAULT '{}',  -- e.g. ARRAY['ORDER_UPDATE','PROMO']
    frequency_limit INTEGER,                      -- max sends per day; NULL means no limit
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    PRIMARY KEY (user_id, channel_type)
);

-- Same trigger pattern as notification_templates: DEFAULT NOW() does not fire on UPDATE.
CREATE TRIGGER trg_preferences_updated_at
    BEFORE UPDATE ON user_preferences
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

To reconstruct a `preferences.UserPreference` for a given user, query all rows for that `user_id` and fold them together. The in-memory `preferences.UserPreferenceStore` is loaded at startup and updated on write-through.

---

## Redis Schema

Rate limit state lives entirely in Redis. Each `(userID, channelType)` pair gets one Redis hash key.

### Key format

```
rl:{userID}:{channelType}
```

Example: `rl:user-42:EMAIL`

### Hash fields

```
prev_count    integer   send count from the previous window
curr_count    integer   send count in the current window
window_start  integer   Unix timestamp (seconds) when the current window started
```

`max_count` and `window_size` are **not** stored per key. They are service configuration values passed to the Lua script as arguments on each call.

### TTL

Set the key TTL to `2 * window_size` on every write. This ensures stale keys for inactive users expire automatically without a manual cleanup job. Two windows covers both `prev_count` and `curr_count` data.

### Atomic operations

Use a **Redis Lua script** to combine `AllowSend` and `RecordSend` into a single atomic operation. This eliminates the TOCTOU gap that exists in the current in-memory implementation between checking `AllowSend` and calling `RecordSend`.

> `MULTI/EXEC` is not an alternative here. It queues commands but cannot branch on values read within the same transaction. Any conditional logic (check limit, then maybe increment) requires a Lua script, which Redis executes atomically as a single command.

```lua
-- Pseudocode for atomic allow+record
local key        = KEYS[1]
local now        = tonumber(ARGV[1])   -- current Unix time in seconds
local window     = tonumber(ARGV[2])   -- window size in seconds
local max_count  = tonumber(ARGV[3])   -- configured max sends per window

local data = redis.call('HGETALL', key)
-- ... parse prev_count, curr_count, window_start from data ...
-- ... advance window(s) if expired (for loop until current) ...
-- ... compute estimatedCount = prev_count * (1 - elapsed/window) + curr_count ...
-- if estimatedCount < max_count:
--     increment curr_count, reset TTL to 2*window, return 1 (allowed)
-- else:
--     return 0 (denied)
```

---

## Webhook Callbacks (Delivery Receipts)

The `notifications` table supports the `SENT -> DELIVERED` and `SENT -> FAILED` transitions, which happen through webhook callbacks from email providers (e.g. SendGrid) or SMS gateways (e.g. Twilio).

Your service exposes an endpoint like `POST /webhooks/delivery`. When a callback arrives:

```sql
UPDATE notifications
   SET status       = $1,   -- 'DELIVERED' or 'FAILED'
       delivered_at = $2    -- timestamp from the provider callback
 WHERE id = $3;
```

`sent_at` is set earlier by the service when the channel first accepts the send. `delivered_at` is set here by the webhook. These are two distinct events on two distinct columns.

Not all channels support delivery receipts. For those channels, `SENT` is the terminal success state and `delivered_at` remains NULL.

---

## Summary

```
PostgreSQL
├── notifications         (append-only history, queryable by user/status)
├── notification_templates (template registry, source of truth for in-memory cache)
└── user_preferences      (per user+channel settings, write-through to in-memory store)

Redis
└── rl:{userID}:{channelType}  (sliding window rate limit state, auto-expiring)
```
