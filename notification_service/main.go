package main

import (
	"fmt"
	"time"

	"notification_service/channel"
	"notification_service/notification"
	"notification_service/preferences"
	"notification_service/ratelimiter"
	"notification_service/retry"
	"notification_service/service"
	"notification_service/template"
)

func main() {
	// 1. Build all subsystems.

	// Rate limiter: max 3 sends per user per channel per minute (small for demo).
	rl := ratelimiter.NewSlidingWindowRateLimiter(3, time.Minute)

	// Template manager.
	tm := template.NewTemplateManager()
	tm.AddTemplate("order_shipped", "Hello {userName}, your order {orderId} has shipped!")
	tm.AddTemplate("otp", "Your OTP is {otp}. It expires in 5 minutes.")
	tm.AddTemplate("promo", "Hi {userName}, check out our sale!")

	// User preferences.
	up := preferences.NewUserPreferenceStore()

	// Alice: email and push enabled, opted into order_updates and security_alerts.
	up.SetPreference(preferences.UserPreference{
		UserID:          "alice@example.com",
		EnabledChannels: []notification.ChannelType{notification.ChannelEmail, notification.ChannelPush},
		OptedInTypes:    []string{"order_updates", "security_alerts"},
	})

	// Bob: email only, opted into order_updates (not marketing).
	up.SetPreference(preferences.UserPreference{
		UserID:          "bob@example.com",
		EnabledChannels: []notification.ChannelType{notification.ChannelEmail},
		OptedInTypes:    []string{"order_updates"},
	})

	// Channel factory: register all three channel singletons.
	factory := channel.NewFactory()
	factory.RegisterChannel(channel.NewEmailChannel())
	factory.RegisterChannel(channel.NewSMSChannel())
	factory.RegisterChannel(channel.NewPushChannel())

	// Retry policy: 3 retries, base 1s, max 10s, jitter on.
	rp := &retry.Policy{
		MaxRetries: 3,
		BaseDelay:  1 * time.Second,
		MaxDelay:   10 * time.Second,
		Jitter:     true,
	}

	// Notification service: batch size 2, batch window 5 seconds.
	svc := service.NewNotificationService(rl, tm, up, factory, rp, 2, 5*time.Second)
	defer svc.Stop()

	// 2. Demo scenarios.

	fmt.Println("============================================")
	fmt.Println("  SCENARIO 1: Normal email (LOW priority)")
	fmt.Println("============================================")
	// LOW priority: rate limit checked, then added to the email batch.
	// Returns PENDING because the batch has not flushed yet (needs 2 items or 5s).
	result := svc.SendNotification(notification.Notification{
		UserID:      "alice@example.com",
		Type:        "order_updates",
		ChannelType: notification.ChannelEmail,
		Priority:    notification.PriorityLow,
		TemplateID:  "order_shipped",
		Variables:   map[string]string{"userName": "Alice", "orderId": "ORD-001"},
	})
	printResult(result)

	fmt.Println("\n============================================")
	fmt.Println("  SCENARIO 2: URGENT notification (bypasses rate limit + batching)")
	fmt.Println("============================================")
	result = svc.SendNotification(notification.Notification{
		UserID:      "alice@example.com",
		Type:        "security_alerts",
		ChannelType: notification.ChannelEmail,
		Priority:    notification.PriorityUrgent,
		TemplateID:  "otp",
		Variables:   map[string]string{"otp": "847291"},
	})
	printResult(result)

	fmt.Println("\n============================================")
	fmt.Println("  SCENARIO 3: Rate limiting (hit the 3/min cap)")
	fmt.Println("============================================")
	// HIGH priority: checks the rate limit, skips batching.
	// The batch from scenario 1 has not flushed yet, so RecordSend for that email
	// has not been called. The counter starts at 0 here.
	// Sends #2, #3, #4 succeed (count goes 0->1->2->3).
	// Send #5 is denied: estimatedCount (3) is not less than maxCount (3).
	for i := 2; i <= 5; i++ {
		r := svc.SendNotification(notification.Notification{
			UserID:      "alice@example.com",
			Type:        "order_updates",
			ChannelType: notification.ChannelEmail,
			Priority:    notification.PriorityHigh,
			TemplateID:  "order_shipped",
			Variables:   map[string]string{"userName": "Alice", "orderId": fmt.Sprintf("ORD-%03d", i)},
		})
		fmt.Printf("Send #%d -> ", i)
		printResult(r)
	}

	fmt.Println("\n============================================")
	fmt.Println("  SCENARIO 4: Opted-out user (marketing blocked)")
	fmt.Println("============================================")
	result = svc.SendNotification(notification.Notification{
		UserID:      "bob@example.com",
		Type:        "marketing",
		ChannelType: notification.ChannelEmail,
		Priority:    notification.PriorityLow,
		TemplateID:  "promo",
		Variables:   map[string]string{"userName": "Bob"},
	})
	printResult(result)

	fmt.Println("\n============================================")
	fmt.Println("  SCENARIO 5: Bulk notifications")
	fmt.Println("============================================")
	bulk := []notification.Notification{
		{
			UserID:      "alice@example.com",
			Type:        "order_updates",
			ChannelType: notification.ChannelEmail,
			Priority:    notification.PriorityUrgent, // bypass the exhausted rate limit
			TemplateID:  "order_shipped",
			Variables:   map[string]string{"userName": "Alice", "orderId": "ORD-100"},
		},
		{
			UserID:      "bob@example.com",
			Type:        "order_updates",
			ChannelType: notification.ChannelEmail,
			Priority:    notification.PriorityUrgent,
			TemplateID:  "order_shipped",
			Variables:   map[string]string{"userName": "Bob", "orderId": "ORD-101"},
		},
	}
	results := svc.SendBulkNotifications(bulk)
	for i, r := range results {
		fmt.Printf("Bulk[%d] -> ", i)
		printResult(r)
	}

	fmt.Println("\n============================================")
	fmt.Println("  SCENARIO 6: Channel not enabled for user")
	fmt.Println("============================================")
	// Alice has SMS disabled in her preferences -- channel check fails before anything else.
	result = svc.SendNotification(notification.Notification{
		UserID:      "alice@example.com",
		Type:        "order_updates",
		ChannelType: notification.ChannelSMS,
		Priority:    notification.PriorityHigh,
		Message:     "Your order has shipped!",
	})
	printResult(result)
}

func printResult(r notification.NotificationResult) {
	if r.Success {
		fmt.Printf("SUCCESS | id=%s status=%s\n", r.NotificationID, r.Status)
	} else {
		fmt.Printf("FAILED  | id=%s reason=%q\n", r.NotificationID, r.Error)
	}
}
