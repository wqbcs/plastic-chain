package ws_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/plastic-chain/backend/internal/ws"
)

type testProvider struct{}

func (testProvider) BuildPayload() ([]byte, error) { return []byte(`{"type":"ping"}`), nil }

// TestQARoomIsolation verifies that publishing to one room does NOT deliver to
// a client in a different room, and that BroadcastGlobal still reaches everyone
// (backward-compatible ops dashboard behavior). This guards the FE-3 / SP-1
// room model from regressions (Q2).
func TestQARoomIsolation(t *testing.T) {
	hub := ws.NewHub(testProvider{}, 3*time.Second, "board:live")
	go hub.Run()
	defer hub.Shutdown()

	// Two clients in different rooms.
	cA := ws.NewClient(hub, nil, 1, true)
	cB := ws.NewClient(hub, nil, 2, true)
	hub.Register(cA)
	hub.Register(cB)
	hub.Subscribe(cA, "user:1")
	hub.Subscribe(cB, "user:2")

	// Give the Run loop time to process register/subscribe channels.
	time.Sleep(50 * time.Millisecond)

	// Publish to user:1 — only cA should receive.
	hub.PublishToUser(1, []byte("hello-a"))
	msg, ok := cA.RecvTimeout(500 * time.Millisecond)
	require.True(t, ok)
	require.Equal(t, "hello-a", string(msg))
	// cB must NOT receive the user:1 message (room isolation).
	_, ok = cB.RecvTimeout(200 * time.Millisecond)
	require.False(t, ok, "cB should NOT receive user:1 message (room isolation broken)")

	// Global broadcast reaches both.
	hub.BroadcastGlobal([]byte("global"))
	msg, ok = cA.RecvTimeout(500 * time.Millisecond)
	require.True(t, ok)
	require.Equal(t, "global", string(msg))
	msg, ok = cB.RecvTimeout(500 * time.Millisecond)
	require.True(t, ok)
	require.Equal(t, "global", string(msg))
}
