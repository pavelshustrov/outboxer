package user_created

// Payload represents the data structure for user_created events.
type Payload struct {
	UserID   int64  `json:"user_id"`
	Username string `json:"username"`
}
