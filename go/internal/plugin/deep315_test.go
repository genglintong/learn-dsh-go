package plugin

import (
	"testing"
)

func TestDeep315Host(t *testing.T) {
	s := Spec{Kind: "tarball", Host: "git.example.org"}
	same(t, AttributeFailure("network", "request git.example.org\nerror mirror.example.org", s), "registry")
	same(t, AttributeFailure("network", "error GIT.example.org", s), "spec-host")
	same(t, AttributeFailure("integrity", "error git.example.org", s), "other")
	same(t, AttributeFailure("not-found", "E404", Spec{Kind: "registry"}), "registry")
}
