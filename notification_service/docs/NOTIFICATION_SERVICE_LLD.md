# Notification Service: Low Level Design

> **Interview context:** A 45-60 minute LLD question. You are expected to design a production-grade notification service that supports multiple channels, rate limiting, batching, template management, and user preferences. This document covers everything from first principles to advanced trade-offs.

---

## Table of Contents

1. [The Interview Conversation](#1-the-interview-conversation)
2. [Requirements](#2-requirements)
3. [Design Patterns Primer](#3-design-patterns-primer)
4. [System Overview](#4-system-overview)
5. [Actors & Use Cases](#5-actors--use-cases)
6. [Core Entities & Responsibilities](#6-core-entities--responsibilities)
7. [Class Diagram (UML)](#7-class-diagram-uml)
8. [End-to-End Request Flow](#8-end-to-end-request-flow)
9. [Detailed Component Flows](#9-detailed-component-flows)
   - [9.1 Full Sequence Diagram](#91-full-sequence-diagram)
   - [9.2 Rate Limiting Internals](#92-rate-limiting-internals)
   - [9.3 Concurrency & Fine-Grained Locking](#93-concurrency--fine-grained-locking)
10. [Strategy Pattern: Channel Selection](#10-strategy-pattern-channel-selection)
11. [Factory Pattern: Channel Creation](#11-factory-pattern-channel-creation)
12. [Template Method Pattern: Sending Flow](#12-template-method-pattern-sending-flow)
13. [Rate Limiting Deep Dive](#13-rate-limiting-deep-dive)
14. [Batching Deep Dive](#14-batching-deep-dive)
15. [Template Management](#15-template-management)
16. [Retry Mechanism with Exponential Backoff](#16-retry-mechanism-with-exponential-backoff)
17. [User Preferences Management](#17-user-preferences-management)
18. [Priority Handling & Bypass Logic](#18-priority-handling--bypass-logic)
19. [Concurrency & Thread Safety](#19-concurrency--thread-safety)
20. [Relationships & Associations](#20-relationships--associations)
21. [Design Trade-offs & Extensibility](#21-design-trade-offs--extensibility)
22. [Interview Cheat Sheet](#22-interview-cheat-sheet)

---

## 1. The Interview Conversation

The best way to open this problem is a structured Q&A. Here is what a strong candidate covers in the first 5-8 minutes:

| Candidate Question | Interviewer Answer |
|---|---|
| What notification channels should we support? | Email, SMS, and push notifications. Design to easily add new channels. |
| How should rate limiting work? | Prevent sending too many notifications to the same user per time window (e.g., max 10/hour per user per channel). Configurable per channel and per user. |
| What is batching and how should it work? | Group multiple notifications into one delivery (e.g., email digest). Configurable batch size and time window. |
| How are templates managed? | Templates have placeholders (e.g., `{userName}`, `{orderId}`). Stored and retrieved by template ID. Different templates per channel and notification type. |
| Can users control preferences? | Yes: opt-in/out per channel, per notification type, and set frequency limits. |
| What happens when a notification fails? | Retry with exponential backoff. After max retries, mark as FAILED and log for manual review. |
| Should there be priority levels? | Yes: LOW, MEDIUM, HIGH, URGENT. Higher priority bypasses rate limiting and batching for immediate delivery. |
| How should concurrent requests be handled? | Thread-safe. Multiple goroutines can process in parallel, but rate limiting and batching must be synchronized. |

---

## 2. Requirements

### Functional Requirements

- Send notifications through multiple channels: **Email, SMS, Push**
- **User preferences**: opt-in/out per channel, per notification type, frequency limits
- **Rate limiting**: max N notifications per user per channel per time window (configurable)
- **Batching**: group notifications for efficient delivery (configurable size + time window)
- **Template management**: create, retrieve, and render templates with dynamic variable substitution
- **Priority levels**: LOW, MEDIUM, HIGH, URGENT; higher priority bypasses rate limiting and batching
- **Retry mechanism**: exponential backoff on failure, configurable max retries
- **Status tracking**: PENDING -> SENT / FAILED / DELIVERED with full history
- **Bulk notifications**: send to multiple users at once
- Validate user preferences and channel availability before sending

### Non-Functional Requirements

- **Single Responsibility Principle**: each class owns one concern
- **Open/Closed**: add new channels without modifying existing code (Strategy + Factory)
- **Thread safety**: correct behavior under concurrent goroutines (mutexes, sync primitives)
- **Efficient rate limiting**: sliding window or token bucket, O(1) per check
- **Efficient batching**: time-based and size-based triggers
- **Memory management**: clean up expired rate limit records and completed notifications
- Easy to test, with clear interfaces and minimal coupling

> **Single Responsibility Principle (SRP):** Every class does exactly one job. `RateLimiter` only enforces limits; `TemplateManager` only manages templates. If a class has two unrelated reasons to change, it should be split into two.

> **Open/Closed Principle (OCP):** A class should be open for extension but closed for modification. Adding `WhatsAppChannel` should not require editing `NotificationService`. This is achieved here through the Strategy + Factory patterns: new behaviour is added by writing new code, not changing existing code.

---

## 3. Design Patterns Primer

> **For beginners:** These three patterns are the entire structural backbone of this design. Understand these before reading the class diagram.

### Strategy Pattern

Defines a family of algorithms, encapsulates each one, and makes them interchangeable. Here the "algorithm" is *how to send a notification*, which differs by channel (email vs. SMS vs. push).

```
Context (NotificationService) holds a reference to a Strategy (NotificationChannel).
At runtime, it selects EmailChannel, SMSChannel, or PushChannel without knowing the difference.
```

**Why use it?** Adding WhatsApp later means adding one new struct that implements the interface, with zero changes to `NotificationService`.

### Factory Pattern

Centralizes object creation. The `NotificationChannelFactory` creates the right channel instance for a given `ChannelType`, so callers never instantiate channels directly.

**Why use it?** Swapping `EmailChannel` for a mock in tests requires changing one line in the factory, not every call site.

### Template Method Pattern

Defines the *skeleton* of an algorithm in a base type, letting subtypes fill in specific steps. Here the channel interface defines the contract (validate -> prepare -> send -> handle response), and each channel implements its own steps.

**Why use it?** Guarantees every channel follows the same flow, reduces duplication, keeps the high-level algorithm readable.

---

## 4. System Overview

```
+---------------------------------------------------------------------+
|                        Notification Service                         |
|                                                                     |
|  +-----------------+   +-----------------+   +-------------------+  |
|  | RateLimiter     |   | TemplateManager |   | UserPreferences   |  |
|  |                 |   |                 |   |                   |  |
|  | sliding         |   | placeholder     |   | channels, opt-ins,|  |
|  | window          |   | substitution    |   | frequency limits  |  |
|  +-----------------+   +-----------------+   +-------------------+  |
|                                                                     |
|  +-----------------+  +------------------------------------------+  |
|  | BatchProcessor  |  |      NotificationChannelFactory          |  |
|  |                 |  |                                          |  |
|  | size + time     |  |  EMAIL --> EmailChannel                  |  |
|  | based flush     |  |  SMS   --> SMSChannel                    |  |
|  +-----------------+  |  PUSH  --> PushChannel                   |  |
|                       +------------------------------------------+  |
|                                                                     |
|  +-----------------+                                                |
|  | RetryPolicy     |  min(baseDelay * 2^n, maxDelay) + jitter     |
|  +-----------------+                                                |
+---------------------------------------------------------------------+
         ^                                           |
         |  SendNotification(n)                      |  NotificationResult
         |                                           v
   +-------------+                           +----------------+
   | Application |                           | External APIs  |
   |   Service   |                           | (SMTP/SMS/FCM) |
   +-------------+                           +----------------+
```

---

## 5. Actors & Use Cases

### Actors

```
+---------------------------------------------------------+
|                   External Actors                        |
|                                                          |
|  +------------------+   +--------------+               |
|  | Application      |   |    User      |               |
|  | Service          |   |              |               |
|  |                  |   | - Receives   |               |
|  | - Sends notif    |   |   notifs     |               |
|  |   requests       |   | - Manages    |               |
|  | - Sends bulk     |   |   prefs      |               |
|  |   notifications  |   +--------------+               |
|  +------------------+                                   |
|                                                          |
|  +--------------------------------------------+         |
|  |             System Administrator            |         |
|  |                                            |         |
|  |  - Manages templates                       |         |
|  |  - Configures rate limit rules             |         |
|  |  - Monitors failed notifications           |         |
|  +--------------------------------------------+         |
+---------------------------------------------------------+
```

### Use Cases

| # | Use Case | Actor |
|---|---|---|
| 1 | Send single notification via preferred channel | Application Service |
| 2 | Send bulk notifications to multiple users | Application Service |
| 3 | Set/update user preferences (channel, type, frequency) | User |
| 4 | Create and manage notification templates | System Admin |
| 5 | Query notification status and history | Application Service |
| 6 | Configure rate limiting rules per channel | System Admin |
| 7 | Batch notifications for efficient delivery | System (automatic) |
| 8 | Retry failed notifications automatically | System (automatic) |
| 9 | Send URGENT notifications immediately (bypass limits) | Application Service |
| 10 | Query delivery analytics | System Admin |

---

## 6. Core Entities & Responsibilities

| Entity | Type | Responsibility |
|---|---|---|
| `NotificationService` | Struct (orchestrator/facade) | Main entry point. Coordinates all components. Validates requests, applies business rules (rate limiting, batching, priority), delegates to channels. |
| `NotificationChannel` | Interface | Contract for all channels. Defines `Send`, `GetChannelType`. Enables the Strategy Pattern. |
| `EmailChannel` | Struct | Validates email, prepares HTML/text message, calls SMTP service. |
| `SMSChannel` | Struct | Validates phone number, prepares SMS text, calls SMS gateway. |
| `PushChannel` | Struct | Validates device token, prepares push payload, calls FCM/APNS. |
| `NotificationChannelFactory` | Struct | Creates channel instances from `ChannelType`. Registry pattern; channels are singletons created at startup and reused. |
| `RateLimiter` | Interface | Checks and records notification sends. Enforces per-user per-channel limits. |
| `TemplateManager` | Interface | Stores templates, renders with dynamic variable substitution. |
| `UserPreferences` | Interface | Stores enabled channels, opted-in types, frequency limits per user. |
| `BatchProcessor` | Struct | Accumulates notifications, flushes when size limit or time window is reached. |
| `RetryPolicy` | Struct | Calculates exponential backoff delays, determines if a retry should be attempted based on the current retry count. |
| `Notification` | Struct (value object) | Holds message, recipient, channel, priority, template ID, variables, status, retry count. |
| `NotificationResult` | Struct | Holds success/failure, error, status, timestamp. |
| `RateLimitInfo` | Struct | Holds count, window start time, max count, window size. Owned by RateLimiter. |

> **Facade Pattern:** A facade hides the complexity of multiple subsystems behind a single simple interface. The caller just calls `SendNotification(n)` without knowing about `RateLimiter`, `TemplateManager`, `BatchProcessor`, or `RetryPolicy`. All coordination happens inside. This keeps the caller's code simple and decoupled from internal changes.

### Notification Status Lifecycle

A notification moves through the following states:

```mermaid
stateDiagram-v2
    [*] --> PENDING : notification created
    PENDING --> SENT : channel.Send() succeeds
    PENDING --> FAILED : max retries exhausted
    SENT --> DELIVERED : delivery confirmation received (webhook)
    SENT --> FAILED : delivery receipt indicates bounce or error
    FAILED --> [*] : logged for manual review
    DELIVERED --> [*]
```

> `SENT` means the channel accepted the message. `DELIVERED` requires a callback or delivery receipt from the downstream provider (e.g., email bounce webhook, SMS delivery report). Not all channels support `DELIVERED`; in that case `SENT` is the terminal success state.

> **What is a Webhook?** A webhook is an HTTP callback that an external service (e.g., SendGrid for email, Twilio for SMS) calls on *your* server when a delivery event occurs (delivered, bounced, opened). This is how `SENT -> DELIVERED` or `SENT -> FAILED` transitions happen in practice. Your service exposes an endpoint like `POST /webhooks/delivery`, and the provider calls it with the result.

---

## 7. Class Diagram (UML)

```mermaid
classDiagram
    class NotificationService {
        -rateLimiter RateLimiter
        -templateManager TemplateManager
        -userPreferences UserPreferences
        -channelFactory NotificationChannelFactory
        -batchProcessor BatchProcessor
        -retryPolicy RetryPolicy
        -notificationHistory sync.Map
        +SendNotification(n Notification) NotificationResult
        +SendBulkNotifications(ns []Notification) []NotificationResult
    }

    class RateLimiter {
        <<interface>>
        +AllowSend(userID string, ch ChannelType) bool
        +RecordSend(userID string, ch ChannelType)
    }

    class RateLimiterImpl {
        -limits map~string~RateLimitInfo
        -mu sync.RWMutex
        -keyLocks map~string~sync.Mutex
        +AllowSend(userID string, ch ChannelType) bool
        +RecordSend(userID string, ch ChannelType)
    }

    class RateLimitInfo {
        +Count int
        +MaxCount int
        +WindowStart time.Time
        +WindowSize time.Duration
        +IsExpired() bool
        +IsWithinLimit() bool
        +Increment()
    }

    class TemplateManager {
        <<interface>>
        +RenderTemplate(id string, vars map) string
        +GetTemplate(id string) string
        +AddTemplate(id string, tmpl string)
    }

    class TemplateManagerImpl {
        -templates map~string~string
        -mu sync.RWMutex
        +RenderTemplate(id string, vars map) string
        +GetTemplate(id string) string
        +AddTemplate(id string, tmpl string)
    }

    class UserPreferences {
        <<interface>>
        +GetEnabledChannels(userID string) []ChannelType
        +IsOptedIn(userID string, notifType string) bool
        +SetPreference(userID string, pref UserPreference)
    }

    class UserPreferencesImpl {
        -prefs map~string~UserPreference
        -mu sync.RWMutex
        +GetEnabledChannels(userID string) []ChannelType
        +IsOptedIn(userID string, notifType string) bool
        +SetPreference(userID string, pref UserPreference)
    }

    class UserPreference {
        +UserID string
        +EnabledChannels []ChannelType
        +OptedInTypes []string
        +FrequencyLimits map~ChannelType~int
    }

    class NotificationChannelFactory {
        -channels map~ChannelType~NotificationChannel
        +CreateChannel(ct ChannelType) NotificationChannel
        +RegisterChannel(ct ChannelType, ch NotificationChannel)
    }

    class NotificationChannel {
        <<interface>>
        +Send(n Notification) NotificationResult
        +GetChannelType() ChannelType
        +SupportsBatching() bool
    }

    class EmailChannel {
        +Send(n Notification) NotificationResult
        +GetChannelType() ChannelType
        +SupportsBatching() bool
    }

    class SMSChannel {
        +Send(n Notification) NotificationResult
        +GetChannelType() ChannelType
        +SupportsBatching() bool
    }

    class PushChannel {
        +Send(n Notification) NotificationResult
        +GetChannelType() ChannelType
        +SupportsBatching() bool
    }

    class BatchProcessor {
        -batches map~string~NotificationBatch
        -mu sync.Mutex
        -maxBatchSize int
        -windowDuration time.Duration
        +Add(n Notification) bool
        +Flush(batchKey string)
        +FlushAll()
    }

    class NotificationBatch {
        +BatchKey string
        +Notifications []Notification
        +CreatedAt time.Time
    }

    class RetryPolicy {
        -maxRetries int
        -baseDelay time.Duration
        -maxDelay time.Duration
        -jitter bool
        +ShouldRetry(retryCount int) bool
        +GetBackoffDelay(retryCount int) time.Duration
    }

    class Notification {
        +ID string
        +UserID string
        +ChannelType ChannelType
        +Priority NotificationPriority
        +TemplateID string
        +Variables map~string~string
        +Status NotificationStatus
        +RetryCount int
        +CreatedAt time.Time
    }

    class NotificationResult {
        +NotificationID string
        +Success bool
        +Error string
        +Status NotificationStatus
        +SentAt time.Time
    }

    NotificationService --> RateLimiter
    NotificationService --> TemplateManager
    NotificationService --> UserPreferences
    NotificationService --> NotificationChannelFactory
    NotificationService --> BatchProcessor
    NotificationService --> RetryPolicy
    RateLimiterImpl ..|> RateLimiter
    RateLimiterImpl *-- RateLimitInfo : owns
    TemplateManagerImpl ..|> TemplateManager
    UserPreferencesImpl ..|> UserPreferences
    UserPreferencesImpl *-- UserPreference : owns
    NotificationChannelFactory --> NotificationChannel
    EmailChannel ..|> NotificationChannel
    SMSChannel ..|> NotificationChannel
    PushChannel ..|> NotificationChannel
    BatchProcessor *-- NotificationBatch : owns
    NotificationBatch *-- Notification
```

---

## 8. End-to-End Request Flow

This flowchart shows the complete decision tree for every notification request.

```mermaid
flowchart TD
    A([Notification Request]) --> B[Check User Preferences]
    B --> C{Channel enabled\nand opted in?}
    C -->|No| D([Reject: user opted out])
    C -->|Yes| E{Priority?}

    E -->|URGENT| F[Skip rate limit\nSkip batching]
    F --> J[Render Template]

    E -->|HIGH| G[Skip batching\nCheck rate limit]
    G -->|Denied| H([Queue: rate limited])
    G -->|Allowed| J

    E -->|LOW / MEDIUM| I[Check rate limit]
    I -->|Denied| H
    I -->|Allowed| K{Batching\nenabled?}
    K -->|Yes| L[Add to batch\nFlush when full\nor window expires]
    K -->|No| J

    J[Render Template] --> M[Select Channel\nvia Factory]
    M --> N[Send via Channel]

    N -->|Success| O[Record send\nMark SENT]
    N -->|Failure| P[Increment retry count]

    P --> Q{retry count\n< max retries?}
    Q -->|Yes| R[Wait exponential\nbackoff delay]
    R --> N
    Q -->|No| S([Mark FAILED\nLog for review])

    O --> T([Return NotificationResult])
```

---

## 9. Detailed Component Flows

### 9.1 Full Sequence Diagram

Shows exactly which component talks to which, in what order, for a typical notification send.

```mermaid
sequenceDiagram
    participant App as Application
    participant NS as NotificationService
    participant UP as UserPreferences
    participant RL as RateLimiter
    participant TM as TemplateManager
    participant CF as ChannelFactory
    participant CH as NotificationChannel

    App->>NS: SendNotification(notification)

    NS->>UP: GetEnabledChannels(userID)
    UP-->>NS: [EMAIL, SMS]

    NS->>UP: IsOptedIn(userID, notifType)
    UP-->>NS: true

    NS->>RL: AllowSend(userID, channel)
    RL-->>NS: allowed / denied

    alt rate limited and low priority
        NS-->>App: queued / batched
    else allowed or urgent
        NS->>TM: RenderTemplate(templateID, vars)
        TM-->>NS: renderedMessage

        NS->>CF: CreateChannel(channelType)
        CF-->>NS: NotificationChannel (existing singleton)

        NS->>CH: Send(notification)
        CH-->>NS: NotificationResult

        alt success
            NS->>RL: RecordSend(userID, channel)
            NS-->>App: NotificationResult{success: true}
        else failure
            loop retry until success or max retries exhausted
                NS->>NS: RetryPolicy.ShouldRetry(retryCount)
                Note over NS: retryCount++ then wait jittered backoff delay
                NS->>CH: Send(notification)
            end
            alt retry eventually succeeded
                NS->>RL: RecordSend(userID, channel)
                NS-->>App: NotificationResult{success: true}
            else all retries exhausted
                NS-->>App: NotificationResult{success: false}
            end
        end
    end
```

### 9.2 Rate Limiting Internals

Zoom in on how `RateLimiter` and `RateLimitInfo` interact on every send check.

```mermaid
sequenceDiagram
    participant NS as NotificationService
    participant RL as RateLimiter
    participant RLI as RateLimitInfo

    NS->>RL: AllowSend(userID="u1", channel=EMAIL)
    RL->>RLI: GetRateLimitInfo("u1:EMAIL")
    RLI-->>RL: count=5, maxCount=10, windowStart=T-20min

    RL->>RLI: IsExpired()?
    RLI-->>RL: false (window=1hr, only 20min elapsed)

    RL->>RLI: IsWithinLimit()?
    RLI-->>RL: true (5 < 10)

    RL-->>NS: true (send allowed)

    NS->>RL: RecordSend(userID="u1", channel=EMAIL)
    RL->>RLI: Increment()
    Note over RLI: count: 5 -> 6

    Note over NS,RLI: When count reaches 10, AllowSend returns false<br/>until the 1-hour window resets
```

### 9.3 Concurrency & Fine-Grained Locking

Two goroutines serving different users proceed in parallel because they acquire different per-key locks.

```mermaid
sequenceDiagram
    participant G1 as Goroutine 1
    participant G2 as Goroutine 2
    participant RL as RateLimiter
    participant RLI as RateLimitInfo

    G1->>RL: AllowSend(user1, EMAIL)
    Note over RL: keyLocks["user1:EMAIL"] acquired by G1

    G2->>RL: AllowSend(user2, SMS)
    Note over RL: keyLocks["user2:SMS"] acquired by G2 (different key, no wait)

    G1->>RLI: check limit [user1:EMAIL]
    G2->>RLI: check limit [user2:SMS] in parallel

    G1->>RLI: update count [user1:EMAIL]
    G2->>RLI: update count [user2:SMS] in parallel

    G1->>RL: release keyLocks["user1:EMAIL"]
    G2->>RL: release keyLocks["user2:SMS"]

    Note over RL,RLI: Fine-grained locking: minimal contention<br/>Each user-channel pair has its own mutex
```

---

## 10. Strategy Pattern: Channel Selection

The Strategy Pattern lets `NotificationService` treat all channels identically through the `NotificationChannel` interface. The concrete channel is selected at runtime.

```
                    +-----------------------------+
                    |      NotificationChannel     |
                    |         <<interface>>         |
                    |                              |
                    |  Send(n) NotificationResult  |
                    |  GetChannelType() ChannelType |
                    |  SupportsBatching() bool      |
                    +--------------+---------------+
                                   |  implements
              +--------------------+--------------------+
              v                    v                    v
    +------------------+ +------------------+ +------------------+
    |   EmailChannel   | |   SMSChannel     | |   PushChannel    |
    |                  | |                  | |                  |
    | - validate email | | - validate phone | | - validate token |
    | - prepare HTML   | | - prepare text   | | - prepare payload|
    | - call SMTP      | | - call gateway   | | - call FCM/APNS  |
    +------------------+ +------------------+ +------------------+
```

**Key insight:** `NotificationService.SendNotification()` calls `channel.Send(n)`, never checking "is this email or SMS?" That is the entire point of the Strategy Pattern.

---

## 11. Factory Pattern: Channel Creation

```
+--------------------------------------------+
|         NotificationChannelFactory         |
|                                            |
|  registry: map[ChannelType]Channel         |
|  +--------------------------------------+  |
|  |  EMAIL  -->  &EmailChannel{}         |  |
|  |  SMS    -->  &SMSChannel{}           |  |
|  |  PUSH   -->  &PushChannel{}          |  |
|  +--------------------------------------+  |
|                                            |
|  CreateChannel(ct) NotificationChannel     |
|  RegisterChannel(ct, ch)                   |
+--------------------------------------------+
```

> **What is a Singleton?** A singleton ensures only one instance of a type exists in the whole program. Channels are singletons here because they are stateless: they only know *how* to send, they hold no per-request data. Creating a new `&EmailChannel{}` on every notification request would waste memory and initialization cost with no benefit.

> Channels are registered once at startup and reused as singletons. `CreateChannel` is a map lookup, not a constructor call on each request.

**How to extend:** To add WhatsApp:
1. Create `WhatsAppChannel` struct implementing `NotificationChannel`
2. Call `factory.RegisterChannel(WHATSAPP, &WhatsAppChannel{})` at startup
3. Zero changes to `NotificationService`, `RateLimiter`, or any other class

> **Thread safety of the factory:** `RegisterChannel` is only called during program startup (single-threaded initialization), so no lock is needed there. `CreateChannel` is a pure map read during request handling and is safe for concurrent goroutines because the map is never written to again after startup. If channels could be registered at runtime, the factory map would need a `sync.RWMutex`.

---

## 12. Template Method Pattern: Sending Flow

Every channel follows the same high-level algorithm. The interface defines the *what*, each concrete channel defines the *how*.

> **Go note:** Go uses interfaces rather than abstract base classes, so the "template" is enforced by the `NotificationChannel` interface contract. Rate limiting and template rendering are orchestrated by `NotificationService` *before* calling the channel. The channel's responsibility is purely delivery logic.

```
Sending Steps (channel's responsibility):
------------------------------------------
Step 1: ValidateRecipient()    <- channel-specific
Step 2: PrepareMessage()       <- channel-specific
Step 3: Send()                 <- channel-specific
Step 4: HandleResponse()       <- common (parse success/failure from provider)
Step 5: UpdateStatus()         <- common (set SENT or trigger retry)

Steps done by NotificationService before calling the channel:
  - CheckUserPreferences()
  - CheckRateLimit()
  - RenderTemplate()

EmailChannel fills in:          SMSChannel fills in:
  ValidateRecipient -> email fmt   ValidateRecipient -> E.164 phone
  PrepareMessage -> HTML/text      PrepareMessage -> 160-char SMS
  Send -> SMTP call                Send -> SMS gateway API

PushChannel fills in:
  ValidateRecipient -> device token format
  PrepareMessage -> JSON push payload
  Send -> FCM / APNS API
```

> **SMTP (Simple Mail Transfer Protocol):** The standard protocol for sending email over the internet. `EmailChannel` connects to an SMTP server (e.g., SendGrid, AWS SES, Mailgun) which handles actual delivery. Your service never talks directly to Gmail or Outlook; it talks to an SMTP relay that routes to the destination.

> **FCM / APNS:** Firebase Cloud Messaging (Google, for Android) and Apple Push Notification Service (for iOS) are the two official gateways for mobile push notifications. `PushChannel` calls these APIs with the device token and payload. The gateway maintains a persistent connection to the user's device and delivers the push even when the app is closed.

> **E.164:** The international standard format for phone numbers. Numbers start with `+` followed by country code and subscriber number, with no spaces or dashes (e.g., `+14155552671`). `SMSChannel` validates this format before calling the SMS gateway because gateways reject malformed numbers immediately.

---

## 13. Rate Limiting Deep Dive

> **What is Rate Limiting?** Rate limiting is a control mechanism that caps how many operations a client can perform within a time window. Without it, a runaway service or bad actor could send 10,000 notifications to one user per second, overwhelming both the user and your downstream email/SMS provider (which charges per message and throttles abusive callers).

### Algorithm Comparison

| Algorithm | How it works | Accuracy | Memory | Best for |
|---|---|---|---|---|
| **Fixed Window** | Count resets every fixed interval | Low (burst at boundary) | Low | Simple cases |
| **Sliding Window Log** | Record timestamp of every request | High | High (stores all timestamps) | Strict accuracy needed |
| **Sliding Window Counter** | Interpolate using previous window count | High | Low | **Recommended** |
| **Token Bucket** | Tokens replenish at fixed rate; consume on send | Medium | Low | Smooth traffic shaping |

**Recommended choice for LLD interview:** Sliding Window Counter: accurate without storing all timestamps.

> **Fixed Window burst problem:** Suppose the window is 1 hour and the limit is 10. A user can legitimately send 10 at 11:59 and another 10 at 12:00 (new window resets), so 20 notifications arrive within 2 minutes even though the limit says 10/hour. The fixed window does not catch this because it only counts within its own period. Sliding window algorithms solve it by considering activity across the boundary.
>
> ```
> 11:59 |||||||||| (10 sends - allowed, window #1 not yet full)
> 12:00 |||||||||| (10 sends - allowed, window #2 just started)
> Result: 20 notifications in 2 minutes against a 10/hr limit
> ```

> **Sliding Window Counter:** Instead of storing every individual timestamp (Sliding Window Log), it keeps just two numbers: last window's count and this window's count so far. It interpolates between them to estimate how many requests occurred in the last N minutes rolling. Very memory efficient: O(1) per user/channel regardless of request volume.

> **Token Bucket:** Imagine a bucket that fills with tokens at a fixed rate (e.g., 1 token every 6 minutes = 10/hour). Sending a notification consumes one token. If the bucket is empty the send is rejected. The bucket can hold at most `maxBurst` tokens, so short bursts are tolerated but sustained overuse is throttled. Token bucket is simpler to implement than sliding window but allows brief bursts above the per-minute rate.

### Sliding Window Counter Formula

```
currentWindowCount = prevWindowCount x (1 - elapsedFraction) + currentCount

elapsedFraction = timeElapsedInCurrentWindow / windowSize
```

**Example:**
- Window = 60 min, limit = 10
- Previous window count = 8
- 15 min into current window (25% elapsed)
- Current window count so far = 2
- Estimated count = 8 x 0.75 + 2 = 8 -> limit not reached (8 < 10), allow send

### Rate Limit State

```
key: "userID:CHANNEL"  -->  RateLimitInfo
                             +-- Count: 5
                             +-- MaxCount: 10
                             +-- WindowStart: 2024-01-01 09:00:00
                             +-- WindowSize: 1 hour

Outer map:  sync.RWMutex (many concurrent readers, exclusive on write)
Per-key:    sync.Mutex in keyLocks map (fine-grained; prevents TOCTOU on check+increment)
```

### Priority Bypass Rules

```
URGENT  -->  skip rate limiter entirely -> send immediately
HIGH    -->  check rate limiter -> send if allowed (skip batching)
MEDIUM  -->  check rate limiter -> batch if allowed
LOW     -->  check rate limiter -> batch if allowed
```

---

## 14. Batching Deep Dive

### What is Batching?

Instead of sending 10 separate emails to a user, group them into a single "digest" email. This reduces:
- API calls to external services (cost savings)
- Number of notifications hitting a user's inbox (better UX)

### Batch Key

```
batchKey = userID + ":" + channelType
Example:  "user123:EMAIL"
```

Each `batchKey` maps to a `NotificationBatch` that accumulates notifications.

### Flush Triggers

```
+-------------------------------------------------+
|               BatchProcessor                     |
|                                                  |
|  Add(notification)                               |
|    +-- If batch does not exist: create it        |
|    +-- Append notification to batch              |
|    +-- Check flush conditions:                   |
|          +-- Size trigger: len >= maxBatchSize   |
|          |   +-- Flush immediately               |
|          +-- Time trigger: now - createdAt >= W  |
|              +-- Background ticker flushes       |
|                                                  |
|  Flush(batchKey)                                 |
|    +-- Retrieve batch                            |
|    +-- Send all notifications as group           |
|    +-- Clear batch                               |
+-------------------------------------------------+
```

### Trade-offs

| Pro | Con |
|---|---|
| Fewer API calls -> lower cost | Latency added (wait for window/size) |
| Email digest -> better UX | More complex implementation |
| Scales better under load | Memory overhead for in-flight batches |

**URGENT notifications always bypass batching** and are sent immediately regardless of batch state.

---

## 15. Template Management

### Template Format

Templates use `{placeholder}` syntax:

```
Template ID: "order_shipped_email"
Template:    "Hello {userName}, your order {orderId} has shipped!"

Variables:   {"userName": "Alice", "orderId": "ORD-456"}

Rendered:    "Hello Alice, your order ORD-456 has shipped!"
```

### Storage & Access Pattern

```
TemplateManagerImpl
+-- templates: map[string]string   (templateID -> template string)
+-- mu: sync.RWMutex               (multiple readers, one writer)

GetTemplate(id)   -> acquires RLock  (safe for concurrent reads)
AddTemplate(id,t) -> acquires Lock   (exclusive write)
RenderTemplate(id, vars):
  1. RLock -> fetch template string
  2. RUnlock
  3. Replace all {placeholder} with vars[placeholder]
  4. Return rendered string
```

### Advanced Extensions (mention in interview)

- **Missing variable handling:** return error vs. leave placeholder as-is (configurable)
- **Localization:** multiple template IDs per language (`order_shipped_email_EN`, `order_shipped_email_FR`)
- **Template validation:** parse at `AddTemplate` time, fail fast on invalid syntax
- **Cache:** pre-render frequently-used templates where variables are static

---

## 16. Retry Mechanism with Exponential Backoff

> **Why Exponential Backoff, not linear?** When a downstream service is overloaded or temporarily down, retrying immediately makes it worse. Linear backoff (`1s, 1s, 1s, ...`) applies constant pressure to an already-struggling service. Exponential backoff (`1s, 2s, 4s, 8s, ...`) doubles the wait each time, giving the service progressively more breathing room to recover. The gap grows fast enough to matter but the max delay cap (`maxDelay`) keeps it from waiting forever.

### Formula

Without jitter (naive):
```
delay = min(baseDelay x 2^retryCount, maxDelay)
```

> **Thundering Herd:** When many clients retry at the exact same calculated delay, they all hit the recovering service simultaneously, creating a spike as large as the original failure. This is a thundering herd: the "recovery" looks identical to the crash from the service's perspective.
>
> ```
> Without jitter:
> t=0s   ||||||||||||||||  (1000 notifications fail)
> t=2s   ||||||||||||||||  (all 1000 retry at once - same spike!)
> t=4s   ||||||||||||||||  (all retry again at once)
>
> With full jitter:
> t=0s   ||||||||||||||||  (1000 notifications fail)
> t=0-2s . . . .  . . .   (retries spread randomly across the window)
> t=0-4s  .  .  .  . .    (second wave also spread out)
> ```
>
> The service sees smooth, manageable load instead of synchronized spikes.

> **Jitter:** Jitter means adding randomness to a delay. Without it, all retries are deterministic and synchronized. With it, each client picks a random delay within the allowed range, so the load spreads uniformly across time.

With full jitter (recommended):
```
cap   = min(baseDelay x 2^retryCount, maxDelay)
delay = random(0, cap)
```

This spreads retries uniformly across the window `[0, cap]`, so the load on the downstream service is smooth instead of spiked.

> AWS's "Exponential Backoff and Jitter" post benchmarks several strategies. Full jitter minimizes total calls under contention; decorrelated jitter (`random(baseDelay, prevDelay x 3)`) is an alternative that also works well.

### Example with `baseDelay=1s`, `maxDelay=60s`, full jitter

> `retryCount` is incremented before computing the delay, so the first retry uses `retryCount=1`, giving `1 * 2^1 = 2s`. This ensures the very first retry waits at least a moment rather than retrying immediately.

| Attempt | retryCount | Cap = min(1s x 2^n, 60s) | Actual delay (with jitter) |
|---|---|---|---|
| 1st retry | 1 | 2 seconds | random(0, 2s) |
| 2nd retry | 2 | 4 seconds | random(0, 4s) |
| 3rd retry | 3 | 8 seconds | random(0, 8s) |
| 4th retry | 4 | 16 seconds | random(0, 16s) |
| 5th retry | 5 | 32 seconds | random(0, 32s) |
| 6th retry | 6 | 64s -> capped at 60s | random(0, 60s) |

### Retry Flow

```
Send() fails
    |
    v
ShouldRetry(retryCount)?
    |
    +-- retryCount < maxRetries -> YES
    |       |
    |       v
    |   retryCount++                           <- increment first
    |   GetBackoffDelay(retryCount) -> cap = min(base*2^retryCount, max)
    |   Apply jitter: delay = random(0, cap)
    |   Wait delay (async; don't block goroutine)
    |       |
    |       +-- Send() again
    |
    +-- retryCount >= maxRetries -> NO
            |
            v
        Mark notification FAILED
        Log for manual review
```

### Configuration

```go
RetryPolicy{
    MaxRetries: 3,
    BaseDelay:  1 * time.Second,
    MaxDelay:   60 * time.Second,
    Jitter:     true,  // apply full jitter to avoid thundering herd
}
```

> Use `time.Duration` for delay fields, not raw ints. This is idiomatic Go and prevents unit confusion.

### Design Note

Different channels can have different retry policies. SMS retries might be more aggressive than marketing emails. Use the Factory Pattern to associate a `RetryPolicy` per channel type.

---

## 17. User Preferences Management

### Preference Structure

```
UserPreference (per user):
+-- EnabledChannels:  [EMAIL, PUSH]       // SMS disabled
+-- OptedInTypes:     [order_updates,     // opted in
|                      security_alerts]
|                     // "marketing" absent = opted out
+-- FrequencyLimits:  {EMAIL: 5/day,
                       PUSH: 20/day}
```

### Validation Flow

```
1. GetEnabledChannels(userID)
       +-- Is requested channel in enabled list?
               No  -> reject (user disabled this channel)

2. IsOptedIn(userID, notificationType)
       +-- Is notification type in opted-in set?
               No  -> reject (user opted out of this type)

3. FrequencyLimit check (delegated to RateLimiter)
       +-- Is user-defined frequency limit exceeded?
               Yes -> reject or queue

All pass -> proceed to send
```

### Default Behavior

When a user has no preferences record:
- All channels enabled
- All notification types opted in
- Use system-level rate limits (not user-defined)

### Thread Safety

```
UserPreferencesImpl
+-- prefs: map[string]UserPreference
+-- mu: sync.RWMutex

GetEnabledChannels() -> RLock (reads fine concurrently)
SetPreference()      -> Lock  (exclusive write)
```

---

## 18. Priority Handling & Bypass Logic

### Priority Levels

| Priority | Rate Limiting | Batching | Delivery |
|---|---|---|---|
| `LOW` | Applied | Applied | Eventual |
| `MEDIUM` | Applied | Applied | Eventual |
| `HIGH` | Applied | **Bypassed** | Soon (immediate if rate allows) |
| `URGENT` | **Bypassed** | **Bypassed** | **Immediate** |

### Decision Logic

```
if priority == URGENT:
    skip rate limiter
    skip batch processor
    renderTemplate -> send directly

elif priority == HIGH:
    skip batch processor
    check rate limiter
    if allowed -> renderTemplate -> send directly
    else -> queue (not drop)

else (LOW / MEDIUM):
    check rate limiter
    if allowed -> add to batch (or send if batching off)
    else -> drop or queue based on config
```

### Real-World Examples

| Priority | Notification Type |
|---|---|
| `URGENT` | Account compromised, password reset OTP, 2FA code |
| `HIGH` | Payment receipt, order shipped, appointment reminder |
| `MEDIUM` | Shipping update, general account alert |
| `LOW` | Newsletter, weekly digest, promotional offer |

---

## 19. Concurrency & Thread Safety

### The Problem

> **What is a Goroutine?** A goroutine is Go's lightweight concurrent unit of execution, similar to a thread but much cheaper. While OS threads use ~8 MB of stack memory, goroutines start at ~2 KB and grow as needed. A Go server handling 1000 concurrent notification requests will run 1000+ goroutines simultaneously, which is why all shared state must be protected.

Multiple goroutines can simultaneously:
- Check the rate limit for the same user
- Add to the same batch
- Read/write templates
- Update notification history

> **What is a Race Condition?** A race condition occurs when two goroutines read and write the same shared data concurrently without coordination, and the final result depends on which goroutine runs first. The outcome is non-deterministic: sometimes correct, sometimes wrong. These are among the hardest bugs to reproduce because they appear only under specific timing conditions.

Without synchronization, you get race conditions. Example: two goroutines both read count=9, both decide "within limit", both send, both increment. You have sent 11 total notifications against a limit of 10 and count is now 11.

> **TOCTOU (Time Of Check To Time Of Use):** A specific type of race condition. G1 *checks* `count=9 < 10` (safe), then before G1 can increment, G2 also *checks* `count=9 < 10` (also looks safe). Now both goroutines *use* the value by sending and incrementing. The gap between the check and the use is the vulnerability. The fix is to hold the lock across both the check AND the increment so no other goroutine can read the stale value in between.

### Mechanisms Used

```
+----------------------------------------------------------------------+
|                      Thread Safety Summary                           |
|                                                                      |
|  Component             Mechanism         Reason                      |
|  --------------------------------------------------------------------|
|  RateLimiter map       sync.RWMutex      Many reads, rare writes     |
|  Per-key locks         sync.Mutex        Fine-grained, low contention|
|  TemplateManager       sync.RWMutex      Read-heavy (many renders)   |
|  UserPreferences       sync.RWMutex      Read-heavy (validate each)  |
|  BatchProcessor        sync.Mutex        Read+write mixed             |
|  notificationHistory   sync.Map          High-concurrency map         |
+----------------------------------------------------------------------+
```

### Fine-Grained Locking Strategy

**Coarse-grained (bad):** One global lock on `RateLimiter` -> every goroutine waits on every other goroutine.

**Fine-grained (good):** One lock per `userID:channel` key -> goroutines serving different users never block each other.

```go
// acquire lock for this specific key only
mu := getLockForKey("user1:EMAIL")
mu.Lock()
defer mu.Unlock()
// check and update count atomically
```

### ReadWriteLock Pattern

> **sync.RWMutex (Read-Write Mutex):** A regular `sync.Mutex` allows only one goroutine at a time, even for reads. `sync.RWMutex` distinguishes between readers and writers: `RLock()` allows unlimited concurrent readers (they do not block each other), while `Lock()` is an exclusive write lock that blocks all other readers and writers. This is ideal for data like templates or user preferences that are read thousands of times per second but written rarely.

For read-heavy stores (templates, preferences):

```go
// Many goroutines can read simultaneously:
tm.mu.RLock()
template := tm.templates[id]
tm.mu.RUnlock()

// Only one goroutine writes at a time (blocks all readers during write):
tm.mu.Lock()
tm.templates[id] = newTemplate
tm.mu.Unlock()
```

### Go-Specific Notes

- Use `sync.Mutex` for critical sections with mixed read/write
- Use `sync.RWMutex` for read-heavy data (templates, prefs)
- Use `sync.Map` for the notification history map (concurrent safe, no manual locking)
- Run tests with `-race` flag to catch race conditions the compiler misses
- Always `defer mu.Unlock()` immediately after `mu.Lock()` to prevent lock leaks on early returns

---

## 20. Relationships & Associations

### Composition (owns lifecycle)

```
NotificationService -----> RateLimiter
NotificationService -----> TemplateManager
NotificationService -----> UserPreferences
NotificationService -----> BatchProcessor
NotificationService -----> RetryPolicy
RateLimiterImpl     -----> RateLimitInfo
BatchProcessor      -----> NotificationBatch
NotificationBatch   -----> []Notification
```

### Aggregation (uses, doesn't own)

```
NotificationService -----o NotificationChannel  (uses via factory)
NotificationService -----o Notification          (processes, doesn't own)
```

### Implementation (interface -> concrete)

```
EmailChannel        --|> NotificationChannel
SMSChannel          --|> NotificationChannel
PushChannel         --|> NotificationChannel
RateLimiterImpl     --|> RateLimiter
TemplateManagerImpl --|> TemplateManager
UserPreferencesImpl --|> UserPreferences
```

### Factory

```
NotificationChannelFactory --creates--> NotificationChannel (various)
```

**Key principle:** Depend on interfaces, not concrete types. `NotificationService` holds `RateLimiter` (interface), not `RateLimiterImpl`. This makes testing trivial: inject a mock.

---

## 21. Design Trade-offs & Extensibility

### Pattern Trade-offs

| Pattern | Pro | Con | Skip when |
|---|---|---|---|
| **Strategy** (channels) | Add new channels without changing service | More types, slight indirection | Only one channel ever |
| **Factory** (channel creation) | Centralized creation, easy mock injection | Extra abstraction layer | Channels are trivially simple |
| **Template Method** (send flow) | Consistent flow across channels | Inheritance coupling risk | Flow varies radically per channel |

### Rate Limiting Algorithm Trade-offs

| Algorithm | Accuracy | Memory | Complexity | Recommendation |
|---|---|---|---|---|
| Sliding Window Counter | High | O(1) per user/channel | Medium | **Best for interview** |
| Token Bucket | Medium | O(1) | Low | Good for burst tolerance |
| Fixed Window | Low | O(1) | Low | Too simple; burst at boundary |
| Sliding Window Log | Highest | O(requests) | High | Overkill unless strict |

### Batching Strategy Trade-offs

| Strategy | Latency | Complexity |
|---|---|---|
| Time-based only | Predictable | Low |
| Size-based only | Variable | Low |
| **Hybrid (time + size)** | Balanced | Medium |

**Always use hybrid:** size trigger prevents unbounded memory growth; time trigger ensures low-volume users still get their notifications.

### Distributed Systems Extension

> Mention this only if the interviewer asks about scaling.

| Component | In-Memory (LLD) | Distributed (HLD) |
|---|---|---|
| Rate limit state | `map[string]*RateLimitInfo` | Redis with TTL |
| Batches | In-process `map` | Message queue (Kafka, SQS) |
| Notification history | `sync.Map` | Database (Postgres, Cassandra) |
| Retry scheduling | In-process goroutines | Celery / Temporal / SQS delay |

For the full SQL table definitions and Redis key schema, see [DATABASE_SCHEMA.md](DATABASE_SCHEMA.md).

### Easy Future Extensions

The design explicitly supports these without modifying existing code:

| Extension | How |
|---|---|
| New channel (WhatsApp, Slack) | Implement `NotificationChannel`, register in factory |
| Advanced rate limiting (Redis) | Swap `RateLimiterImpl` for a Redis-backed implementation |
| Template engine (Go templates) | Swap `TemplateManagerImpl` |
| Scheduled notifications | Add a `Scheduler` component; `NotificationService` unchanged |
| Analytics & tracking | Add Observer pattern on `NotificationResult` (see note below) |
| A/B testing on templates | Add strategy for template selection in `TemplateManager` |
| Multi-language support | Multiple template IDs per locale |

> **Observer Pattern (for analytics):** The Observer Pattern lets multiple "listeners" react to an event without the event source knowing about them. After `NotificationService` finishes a send, it emits a `NotificationResult` event. Registered observers (e.g., `MetricsObserver`, `AuditLogObserver`, `AlertObserver`) each receive it and handle their own concern independently. Adding a new analytics observer requires zero changes to `NotificationService`.
>
> ```
> NotificationService
>   |
>   +-- after send: notify(result)
>         |
>         +-->  MetricsObserver   (increment counters, latency histograms)
>         +-->  AuditLogObserver  (write to audit log)
>         +-->  AlertObserver     (page oncall if URGENT failed)
> ```

---

## 22. Interview Cheat Sheet

### 5-Step HelloInterview Framework (applied)

| Step | What to say | Time |
|---|---|---|
| **1. Requirements** | Ask the 8 questions in Section 1 | 5 min |
| **2. Entities** | `Notification`, `NotificationChannel`, `NotificationService`, `RateLimiter`, `TemplateManager`, `UserPreferences`, `BatchProcessor`, `RetryPolicy` | 3 min |
| **3. Class Design** | Draw the UML: interfaces first, then implementations, then orchestrator | 10 min |
| **4. Implementation** | Walk through the happy path (`SendNotification` -> check prefs -> check rate limit -> render template -> send via channel) | 15 min |
| **5. Extensibility** | Explain Strategy + Factory for new channels; mention Redis for rate limiting at scale | 5 min |

### Patterns to Name-Drop with Justification

| Pattern | One-line justification |
|---|---|
| **Strategy** | "Each channel is a swappable algorithm; adding WhatsApp requires zero changes to `NotificationService`." |
| **Factory** | "Centralized channel creation; testing uses mock channels via the same factory interface." |
| **Template Method** | "All channels follow validate -> prepare -> send -> handle; specific steps differ, flow does not." |

### Three Gotchas Interviewers Look For

1. **Race condition on rate limit:** You must lock before check-and-increment, not just on increment. Classic TOCTOU (Time Of Check To Time Of Use) bug: two goroutines both see count=9, both decide to send, count becomes 11.
2. **URGENT bypass:** Explicitly state that URGENT skips both rate limiting AND batching.
3. **Template rendering thread safety:** `RenderTemplate` reads the template map; it needs at minimum an `RLock`, not no lock.

### Go-Specific Tips

- Use `sync.RWMutex` for read-heavy stores (templates, user preferences)
- Use `sync.Mutex` per bucket/key for rate limiting (not one global lock)
- Use `sync.Map` for notification history (concurrent-safe, no manual locking)
- Return `error` as the second return value from `Send()` - Go convention
- Define `ChannelType`, `NotificationPriority`, `NotificationStatus` as typed `string` or `int` constants, not raw strings
- Use `time.Duration` for all delay fields, not raw ints

### Common Mistakes to Avoid

- Global lock on `RateLimiter`: kills throughput; use per-key locking
- Blocking retry loop in the same goroutine: use a goroutine + timer
- Storing templates without `RWMutex`: concurrent renders will race
- Forgetting that `BatchProcessor.Add()` can trigger an immediate flush (need to hold the lock through the flush too)
- Not handling the "user has no preferences" default case

---

*Document generated for LLD interview prep. No code included by design; implement after mastering the design.*
