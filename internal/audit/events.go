package audit

type Event struct {
	RequestID       string
	RemoteIdentity  string
	Action          string
	TokenIDRedacted bool
	User            string
	Result          string
	ErrorReason     string
}
