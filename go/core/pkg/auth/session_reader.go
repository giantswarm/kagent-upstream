package auth

// SessionReaderSession is a caller admitted to read any Session by ID and
// nothing else: SessionService/GetSession serves it the Session of any creator,
// a deleted Session's tombstone included, after the Authorizer allows the read;
// every other gRPC method, a Session share, and the HTTP endpoints refuse it.
// An AuthProvider returns it for the one machine identity an installation names
// as its session reader, such as a service that maps a Session ID from an
// egress refusal to its Agent. It is never a ControlPlaneSession, which every
// service trusts regardless of ownership.
type SessionReaderSession struct {
	P Principal
}

var _ Session = SessionReaderSession{}

func (s SessionReaderSession) Principal() Principal { return s.P }
