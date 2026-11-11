package digest

// PendingRetries is how many failed digests s is waiting to try again, for tests.
func PendingRetries(s *Sender) int { return len(s.retries) }
