package feishu

// EventEnvelope is the outer shape of every Feishu event callback.
//
// Feishu delivers two shapes to the callback URL:
//  1. type="url_verification" — a one-time handshake when registering the
//     webhook. The server must echo back the Challenge field.
//  2. type="event_callback" — the actual event. The Event field carries
//     the business payload.
type EventEnvelope struct {
	Type      string     `json:"type"`      // "url_verification" | "event_callback"
	Challenge string     `json:"challenge"` // only for url_verification
	Token     string     `json:"token"`     // app verification token
	Event     *EventBody `json:"event"`
}

// EventBody carries the approval_instance status-change event.
type EventBody struct {
	Type         string `json:"type"`          // "approval_instance"
	AppID        string `json:"app_id"`
	TenantKey    string `json:"tenant_key"`
	ApprovalCode string `json:"approval_code"`
	InstanceCode string `json:"instance_code"`
	Status       string `json:"status"`        // PENDING, APPROVED, REJECTED, CANCELED, DELETED, REVERTED
	OperateTime  string `json:"operate_time"`  // unix millis as string
}
