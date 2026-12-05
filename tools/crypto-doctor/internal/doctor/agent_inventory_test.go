package doctor

import (
	"context"
	"testing"
)

func TestAgentInventoryWithoutDirectoryCopy(t *testing.T) {
	m := agentMachine(ed25519Pub, nil)
	m.Files = nil
	fs := CollectAgent(context.Background(), m)
	if len(fs) != 1 || find(fs, "crypto-ssh-agent", ed25519Fingerprint) == nil {
		t.Fatalf("want just the agent fingerprint, got %+v", fs)
	}
}

func TestPublicBlobsRequiresPublicData(t *testing.T) {
	m := agentMachine("", nil)
	m.Files["/home/u/.ssh/label.pub"] = "ssh-ed25519"
	if blobs := publicBlobs(m); len(blobs) != 1 || blobs[""] {
		t.Fatalf("a type label alone must not contribute a public blob: %v", blobs)
	}
}
