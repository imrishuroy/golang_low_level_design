Design a notification service with multi-channel support, rate limiting, batching, template management, and user preferences.

Clarifying Requirements
Candidate
What notification channels should the system support?
Interviewer
The system should support email, SMS, and push notifications. It should be designed to easily add new channels in the future.
Candidate
How should rate limiting work?
Interviewer
Rate limiting should prevent sending too many notifications to the same user within a specific time window (e.g., max 10 notifications per hour per user). This should be configurable per channel and per user.
Candidate
What is batching and how should it be implemented?
Interviewer
Batching allows grouping multiple notifications together to send them efficiently. For example, if a user has 5 notifications queued, they can be batched into a single email digest. Batching should be configurable with batch size limits and time windows.
Candidate
How should templates be managed?
Interviewer
Templates should support placeholders for dynamic content (e.g., user name, order ID). Templates should be stored and retrieved by template ID, and different templates can be used for different channels and notification types.
Candidate
Should users be able to control their notification preferences?
Interviewer
Yes, users should be able to set preferences for which channels they want to receive notifications on, opt-in/opt-out of specific notification types, and set frequency limits.
Candidate
What should happen when a notification fails to send?
Interviewer
The system should implement a retry mechanism with exponential backoff. After a maximum number of retries, the notification should be marked as failed and logged for manual review.
Candidate
Should the system support priority levels for notifications?
Interviewer
Yes, notifications should have priority levels (LOW, MEDIUM, HIGH, URGENT). Higher priority notifications should bypass rate limiting and batching to ensure immediate delivery.
Candidate
How should the system handle concurrent notification requests?
Interviewer
The system should be thread-safe and handle concurrent requests efficiently. Multiple notifications can be processed in parallel, but rate limiting and batching logic must be synchronized to maintain correctness.

Functional Requirements
The system must support sending notifications through multiple channels: email, SMS, and push notifications.
Users must be able to set preferences for notification channels, opt-in/opt-out of specific notification types, and configure frequency limits.
The system must implement rate limiting to prevent sending too many notifications to the same user within a configurable time window (e.g., max 10 notifications per hour per user per channel).
The system must support batching multiple notifications together for efficient delivery, with configurable batch size limits and time windows.
The system must provide template management functionality, allowing creation, retrieval, and updating of notification templates with support for dynamic placeholders.
Notifications must support priority levels (LOW, MEDIUM, HIGH, URGENT), with higher priority notifications bypassing rate limiting and batching for immediate delivery.
The system must implement a retry mechanism with exponential backoff for failed notifications, with configurable maximum retry attempts.
The system must track notification status (PENDING, SENT, FAILED, DELIVERED) and maintain a history of sent notifications.
The system must allow sending notifications to single users or batches of users (bulk notifications).
The system must validate user preferences and channel availability before sending notifications.
Non-Functional Requirements
The design should be object-oriented with clear separation of concerns. Each class should have well-defined responsibilities following the Single Responsibility Principle.
The system should be extensible, allowing easy addition of new notification channels without modifying existing code, achieved through the Strategy and Factory patterns.
Notification sending should be efficient and scalable, handling high throughput with minimal latency, especially for high-priority notifications.
The system must be thread-safe, using appropriate synchronization mechanisms (locks, concurrent data structures) to handle concurrent notification requests without race conditions.
Rate limiting and batching logic should be efficient, using appropriate data structures (e.g., sliding window counters, priority queues) for O(1) or O(log n) operations.
The system should use the Template Method pattern to define the skeleton of the notification sending algorithm, allowing channel-specific implementations to fill in specific steps.
The design should support the Strategy pattern for channel selection, allowing the system to choose the appropriate notification channel at runtime based on user preferences and other factors.
The system should use the Factory pattern for creating notification channel instances without specifying the exact class, enabling easy extension to new channels.
The core functionality should be easy to test, understand, and maintain over time, with clear interfaces and minimal coupling between components.
The system should efficiently manage memory, cleaning up old rate limit records and completed notifications to prevent memory leaks.

1. Problem Analysis & Requirements Breakdown
System Requirements:

Multi-Channel Support: Send notifications via email, SMS, and push notifications
Rate Limiting: Prevent overwhelming users with too many notifications (e.g., max 10 per hour per user per channel)
Batching: Group multiple notifications together for efficient delivery (e.g., email digest)
Template Management: Create, store, and render notification templates with dynamic placeholders
User Preferences: Allow users to control which channels they receive notifications on and opt-in/opt-out of specific types
Retry Mechanism: Automatically retry failed notifications with exponential backoff
Priority Levels: Support LOW, MEDIUM, HIGH, URGENT priorities with higher priorities bypassing rate limiting and batching
Status Tracking: Track notification status (PENDING, SENT, FAILED, DELIVERED) and maintain history
Concurrency: Handle multiple concurrent notification requests efficiently and safely
Key Design Patterns:

Strategy Pattern: Different notification channels (email, SMS, push) are interchangeable algorithms
Factory Pattern: Creates appropriate notification channel instances without specifying exact classes
Template Method Pattern: Defines the skeleton of notification sending algorithm with channel-specific steps

add flow.png here or create mermaid diagram or ascii

2. Identifying Actors & Use Cases
Actors (entities outside the system):

Application Service: Sends notification requests to the notification service
User: Receives notifications and manages preferences
System Administrator: Manages templates, rate limit configurations, and monitors system

2. Identifying Actors & Use Cases
Actors (entities outside the system):

Application Service: Sends notification requests to the notification service
User: Receives notifications and manages preferences
System Administrator: Manages templates, rate limit configurations, and monitors system
Use Cases:

Send single notification to a user via preferred channel
Send bulk notifications to multiple users
Set user preferences for notification channels and types
Create and manage notification templates
Check notification status and history
Configure rate limiting rules per channel
Batch notifications for efficient delivery
Retry failed notifications automatically
Send high-priority notifications immediately (bypass rate limiting and batching)
Query notification delivery status and analytics
Core Entities:

Notification: Represents a single notification request with message, recipient, channel, priority
NotificationService: Main orchestrator that coordinates all components
NotificationChannel: Interface for different notification delivery mechanisms

add request_flow.png here



3. Core Entities & Responsibilities
Core Classes and Their Responsibilities:

NotificationService is the main orchestrator that coordinates notification sending. It manages interactions with rate limiter, template manager, user preferences, channel factory, batch processor, and retry policy. It validates requests, applies business rules (rate limiting, batching, priority handling), and delegates actual sending to appropriate channels.

NotificationChannel (interface) defines the contract for all notification channels. It provides methods for sending notifications, getting channel type, and checking batching support. This enables the Strategy Pattern, allowing different channels to be swapped at runtime.

EmailChannel, SMSChannel, PushChannel are concrete implementations of NotificationChannel. Each handles channel-specific logic like validation, message preparation, and actual sending through external services.

RateLimiter enforces rate limits per user per channel using sliding window or token bucket algorithms. It tracks notification counts within time windows and prevents exceeding configured limits.

TemplateManager manages notification templates, storing them by ID and rendering them with dynamic variable substitution. It handles placeholder replacement (e.g., {userName}, {orderId}) with actual values.

UserPreferences stores and retrieves user preferences for notification channels, opt-in/opt-out status for notification types, and frequency limits. It validates preferences before sending notifications.

NotificationChannelFactory creates appropriate notification channel instances based on channel type. This implements the Factory Pattern, enabling easy extension to new channels.

BatchProcessor groups multiple notifications together for efficient batch sending. It accumulates notifications and sends them when batch size limit is reached or time window expires.

RetryPolicy implements retry logic with exponential backoff for failed notifications. It determines if a notification should be retried and calculates backoff delays.

add uml.png here

4. Relationships & Associations
Composition (strong ownership, lifecycle tied):

NotificationService → RateLimiter, TemplateManager, UserPreferences: Service owns these components
NotificationBatch → Notification: Batch owns notifications
RateLimitInfo → RateLimiterImpl: Rate limiter owns limit info objects
Aggregation (weak ownership, independent lifecycle):

NotificationService → NotificationChannel: Service uses channels but doesn't own them
NotificationService → Notification: Service processes notifications but doesn't own them
NotificationChannel → Notification: Channel processes notifications
TemplateManager → Notification: Manager renders templates for notifications
UserPreferences → UserPreference: Preferences container references user preference objects
Implementation (interface → concrete class):

EmailChannel, SMSChannel, PushChannel → NotificationChannel
RateLimiterImpl → RateLimiter
TemplateManagerImpl → TemplateManager
UserPreferencesImpl → UserPreferences
Factory Relationship:

NotificationChannelFactory → NotificationChannel: Factory creates channel instances

Key Principle: Use composition for core dependencies, aggregation for transient objects, and interfaces for flexibility.


5. Strategy Pattern - Channel Selection
The NotificationChannel interface defines the contract for all notification channels. It provides methods for sending notifications, getting channel type, and checking batching support.

EmailChannel, SMSChannel, PushChannel classes implement NotificationChannel and encapsulate channel-specific logic:

EmailChannel: Validates email addresses, prepares email messages, sends via email service
SMSChannel: Validates phone numbers, prepares SMS messages, sends via SMS service
PushChannel: Validates device tokens, prepares push messages, sends via push service

The NotificationService uses the Strategy Pattern by selecting the appropriate channel at runtime based on user preferences and notification requirements. It doesn't need to know the specific channel implementation details.

Why Strategy Pattern? It allows adding new notification channels (e.g., WhatsApp, Slack) without modifying the NotificationService class. Each channel encapsulates its own behavior, making the system extensible and maintainable.

6. Factory Pattern - Channel Creation
The NotificationChannelFactory class provides a centralized way to create notification channel instances without specifying the exact class. It maintains a registry of channel types and their corresponding implementations.

Factory Implementation:

Maintains a map of ChannelType to NotificationChannel instances
Provides createChannel(ChannelType) method that returns the appropriate channel instance
Can use singleton instances or create new instances based on requirements

Usage in NotificationService:

NotificationChannel channel = channelFactory.createChannel(ChannelType.EMAIL);
channel.send(notification);
Why Factory Pattern? It encapsulates object creation logic, making it easy to add new channels (just register in factory) without modifying code that uses channels. It also enables dependency injection and testing with mock channels.

7. Template Method Pattern - Notification Sending Flow
The Template Method Pattern defines the skeleton of the notification sending algorithm in a base class, allowing subclasses to override specific steps.

Base Flow (defined in NotificationChannel interface or abstract class):

Validate recipient (channel-specific)
Prepare message (channel-specific)
Apply rate limiting (common)
Send notification (channel-specific)
Handle response (common)
Update status (common)
Channel-Specific Implementations:

EmailChannel: Validates email format, prepares HTML/text email, sends via SMTP
SMSChannel: Validates phone number format, prepares SMS text, sends via SMS gateway
PushChannel: Validates device token, prepares push payload, sends via FCM/APNS

Why Template Method Pattern? It ensures consistent notification sending flow across all channels while allowing channel-specific customization. It reduces code duplication and makes the algorithm structure clear.

8. Rate Limiting Implementation
Rate Limiting Strategy:

The RateLimiter interface defines methods for checking if sending is allowed and recording sends. The implementation uses a sliding window counter algorithm.

Sliding Window Counter Algorithm:

Tracks notification count per user per channel within a time window
Uses RateLimitInfo objects to store count, window start time, max count, and window size
Checks if current count is within limit before allowing send
Resets counter when window expires
Thread Safety:

Uses locks (synchronized blocks or ReentrantLock) to ensure thread-safe access
Uses concurrent data structures (ConcurrentHashMap) for storing rate limit info
Fine-grained locking per user-channel combination to minimize contention

add rate_limit.png

Key Considerations:

Memory Management: Clean up expired rate limit entries to prevent memory leaks
Configuration: Allow different rate limits per channel (e.g., 10/hour for email, 5/hour for SMS)
Priority Bypass: High-priority notifications (URGENT) bypass rate limiting
Distributed Systems: In distributed systems, use Redis or similar for shared rate limit state


9. Batching Implementation
Batching Strategy:

The BatchProcessor groups multiple notifications together for efficient delivery. It accumulates notifications and sends them when:

Batch size limit is reached (e.g., 10 notifications)
Time window expires (e.g., 5 minutes)
Manual flush is triggered
Batch Key:

Created from userId + channelType to group notifications for the same user and channel
Ensures notifications for the same user are batched together
Thread Safety:

Uses locks to ensure thread-safe batch operations
Uses concurrent collections for storing batches
Synchronized access when adding notifications and flushing batches


Batch Flush Conditions:

Size-based: When batch reaches maximum size (e.g., 10 notifications)
Time-based: When time window expires (e.g., 5 minutes since first notification)
Priority-based: High-priority notifications flush immediately or create separate batches
Manual: System can trigger flush for all batches
Benefits:

Reduces API calls to external services (email/SMS providers)
Improves efficiency and reduces costs
Better user experience (email digest instead of multiple emails)
Trade-offs:

Adds latency (notifications wait in batch)
More complex implementation
Memory overhead for storing batches

10. Template Management & Rendering
Template Management:

The TemplateManager stores notification templates and renders them with dynamic variables. Templates support placeholders like {userName}, {orderId}, {amount}.

Template Storage:

Templates stored in a map keyed by template ID
Templates are strings with placeholders in {placeholderName} format
Thread-safe access using read-write locks (multiple reads, exclusive writes)
Template Rendering:

Retrieve template by ID
Replace placeholders with actual values from variables map
Handle missing placeholders (either error or leave as-is)
Return rendered message

Example Templates:

Email: "Hello {userName}, your order {orderId} has been shipped!"
SMS: "Hi {userName}, your order {orderId} is out for delivery."
Push: "{userName}, your order is ready for pickup!"
Benefits:

Consistent messaging across notifications
Easy to update message format without code changes
Supports localization (different templates per language)
Reduces code duplication
Implementation Considerations:

Validate template syntax when adding templates
Handle missing variables gracefully
Support nested placeholders or complex expressions (future enhancement)
Cache rendered templates for performance (if variables don't change frequently)

11. Retry Mechanism with Exponential Backoff
Retry Strategy:

The RetryPolicy implements retry logic with exponential backoff for failed notifications. It determines if a notification should be retried and calculates backoff delays.

Exponential Backoff Formula:

delay = baseDelaySeconds * (2 ^ retryCount)
Example with baseDelaySeconds = 1:

Retry 1: delay = 1 * 2^1 = 2 seconds
Retry 2: delay = 1 * 2^2 = 4 seconds
Retry 3: delay = 1 * 2^3 = 8 seconds
Retry 4: delay = 1 * 2^4 = 16 seconds
Retry Flow:

Notification fails to send
Check if retryCount < maxRetries
If yes, calculate backoff delay
Schedule retry after delay
Increment retry count
If max retries reached, mark as FAILED

Configuration:

maxRetries: Maximum number of retry attempts (e.g., 3)
baseDelaySeconds: Base delay for exponential backoff (e.g., 1 second)
maxDelaySeconds: Maximum delay cap (e.g., 60 seconds) to prevent excessive delays
Benefits:

Handles transient failures (network issues, service downtime)
Reduces load on external services during outages
Improves reliability and delivery rates
Considerations:

Use async retry scheduling to avoid blocking
Log retry attempts for monitoring
Different retry policies per channel (SMS might need different strategy than email)


12. User Preferences Management
User Preferences Structure:

The UserPreferences interface manages user preferences for notification channels and types. It stores:

Enabled Channels: Set of channels user wants to receive notifications on (EMAIL, SMS, PUSH)
Opted-In Types: Set of notification types user has opted into (e.g., "order_updates", "marketing", "security_alerts")
Frequency Limits: Per-channel frequency limits (e.g., max 5 emails per day)
Preference Validation Flow:

Check if user has enabled the requested channel
Check if user has opted into the notification type
Check if frequency limits are respected
If all checks pass, allow sending


Default Preferences:

If user has no preferences set, use system defaults (e.g., all channels enabled, all types opted in)
Allow users to update preferences at any time
Preferences take effect immediately
Implementation:

Store preferences in memory (for LLD) or database (for production)
Use read-write locks for thread-safe access
Cache preferences for performance
Support bulk preference updates
Benefits:

Respects user privacy and preferences
Reduces notification fatigue
Improves user experience
Compliance with regulations (GDPR, CAN-SPAM)

13. Priority Handling & Bypass Logic
Priority Levels:

Notifications have priority levels: LOW, MEDIUM, HIGH, URGENT

Priority-Based Behavior:

LOW/MEDIUM: Normal flow - rate limiting and batching apply
HIGH: May bypass batching but still rate limited
URGENT: Bypasses both rate limiting and batching for immediate delivery
Bypass Logic:

if (notification.getPriority() == NotificationPriority.URGENT) {
    // Skip rate limiting
    // Skip batching
    // Send immediately
} else if (notification.getPriority() == NotificationPriority.HIGH) {
    // Skip batching
    // Apply rate limiting
    // Send immediately if rate limit allows
} else {
    // Normal flow: rate limiting + batching
}

Use Cases:

URGENT: Security alerts, password reset, critical system notifications
HIGH: Order confirmations, payment receipts, important updates
MEDIUM/LOW: Marketing emails, newsletters, general updates
Implementation Considerations:

Priority should be set by the application/service sending the notification
System should validate priority levels
Monitoring and alerting for URGENT notifications to ensure delivery
Different retry policies for different priorities (URGENT might retry more aggressively)


14. Concurrency & Thread Safety
Thread Safety Mechanisms:

The system uses multiple mechanisms to ensure thread safety when handling concurrent notification requests:

ConcurrentHashMap for system-level collections (notificationHistory, batches) - provides thread-safe concurrent reads/writes without external synchronization.

Synchronized blocks (synchronized (lock)) in critical sections:

Rate limit checking and updating
Batch operations (adding notifications, flushing)
Template retrieval and rendering
User preference updates
ReadWriteLock for read-heavy operations:

Template retrieval (multiple readers)
User preference reads (multiple readers)
Exclusive locks only for writes
Fine-grained locking (per user-channel combination) to minimize contention:

Rate limiting uses separate locks per user-channel key
Batches use separate locks per batch key

add concurrency_and_thread.png


Design Choices:

Fine-grained locking: Reduces contention compared to system-wide locking
Concurrent collections: Efficient for high-throughput scenarios
ReadWriteLock: Optimizes for read-heavy workloads
Synchronized blocks: Simple and effective for critical sections
Performance Considerations:

Lock contention can become a bottleneck under high load
Consider lock-free data structures for extreme performance (e.g., AtomicReference, CAS operations)
Monitor lock wait times and contention metrics


15. Design Trade-offs & Extensibility
Design Choices:

Strategy Pattern (for channels):

Pro: Easy to add new channels, testable, decoupled
Con: More classes, slight overhead
When to avoid: Single channel, simple logic
Factory Pattern (for channel creation):

Pro: Centralized creation, easy extension
Con: Additional abstraction layer
When to avoid: Simple, fixed set of channels
Template Method Pattern (for sending flow):

Pro: Consistent flow, reduces duplication
Con: Less flexible, inheritance coupling
Alternative: Composition with strategy
Rate Limiting Algorithm:

Sliding Window: Accurate, memory intensive
Token Bucket: Efficient, less accurate
Fixed Window: Simple, can burst at window boundary
Choice: Sliding window for accuracy, token bucket for performance
Batching Strategy:

Time-based: Predictable, may delay notifications
Size-based: Efficient, variable latency
Hybrid: Best of both, more complex
Choice: Hybrid approach for balance

Future Extensions (easily added via existing patterns):

New channels (WhatsApp, Slack) - add via Strategy + Factory
Advanced rate limiting (distributed, Redis-based) - swap implementation
Template engine (Jinja2, Mustache) - swap TemplateManager implementation
Notification scheduling (send at specific time) - add scheduler component
Analytics and tracking - add observer pattern
A/B testing - add strategy for template selection
Multi-language support - extend TemplateManager
Key Principle: Design patterns enable extensibility without modifying existing code, fulfilling the requirement that "the system should be easy to extend in the future."