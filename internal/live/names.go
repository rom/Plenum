package live

import "hash/fnv"

var adjectives = []string{
	"Brave", "Calm", "Clever", "Curious", "Daring", "Eager", "Fair", "Gentle", "Happy", "Jolly",
	"Kind", "Lively", "Lucky", "Mighty", "Nimble", "Proud", "Quick", "Quiet", "Sharp", "Shiny",
	"Smart", "Sunny", "Swift", "Witty", "Bold", "Bright", "Cosy", "Frosty", "Golden", "Zesty",
}

var animals = []string{
	"Otter", "Moose", "Lynx", "Puffin", "Fox", "Owl", "Seal", "Badger", "Hare", "Reindeer",
	"Wolf", "Eagle", "Heron", "Beaver", "Falcon", "Panda", "Koala", "Dolphin", "Penguin", "Tiger",
	"Squirrel", "Hedgehog", "Swan", "Raven", "Salmon", "Bear", "Gecko", "Crane", "Bison", "Orca",
}

// FunName returns a deterministic friendly pseudonym for a participant id,
// used on quiz leaderboards when the participant did not choose a nickname.
func FunName(pid string) string {
	h := fnv.New32a()
	h.Write([]byte(pid))
	v := h.Sum32()
	return adjectives[v%uint32(len(adjectives))] + " " + animals[(v/uint32(len(adjectives)))%uint32(len(animals))]
}
