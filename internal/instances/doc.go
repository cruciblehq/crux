// Package instances keeps what crux knows about each instance it created.
//
// A record holds the instance identifier crux checks on every connection and,
// until enrollment completes, the enrollment token, which is used once.
// Records are readable only by the user, because the token lets an agent
// enroll its instance.
package instances
