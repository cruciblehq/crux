package crex

// Who is at fault for a failure.
//
// Blame decides how a failure is handled: whether its cause is shown, whether
// it is logged as a failure of the program, and whether it is worth a report
// to the developers. Sometimes nobody can know: a disk may be full because of
// the program or because of anything else on it. The zero value is [BlameUnknown].
type Blame string

const (
	BlameUnknown   Blame = ""          // Nobody who handled the failure knew who is at fault.
	BlameUser      Blame = "user"      // Whoever made the request, who can fix it by changing the request.
	BlameSystem    Blame = "system"    // The environment, such as the machine, the network, or a service.
	BlameDeveloper Blame = "developer" // The developers of the program, whose code has a defect.
)

// Returns the blame as plain text, which is empty when it is unknown.
func (b Blame) String() string {
	return string(b)
}

// Whether the user can recover from the failure of err by changing the
// request, since the user is at fault.
func IsUserRecoverable(err error) bool {
	return BlameOf(err) == BlameUser
}

// Whether the failure of err is worth a report to the developers, since they
// are at fault or nobody knows who is.
func IsReportable(err error) bool {
	blame := BlameOf(err)
	return blame == BlameDeveloper || blame == BlameUnknown
}
