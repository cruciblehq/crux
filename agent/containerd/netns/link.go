package netns

// How the name of every container's link on the instance starts.
//
// The firewall closes off every link whose name starts with it, so a link
// named this way is a container's, and no other link may be.
const LinkNamePrefix = "crux"
