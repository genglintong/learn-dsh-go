package main

import "encoding/json"

// Coordinates declared by opaque plugins remain in their original physical
// numbering. Only the event's own sequence needs to follow the V4 envelope.
type sdkOpaqueEvent struct {
	data, surface json.RawMessage
	sources       []int
}
