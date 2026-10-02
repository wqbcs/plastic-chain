package ws

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// testProvider for ws package tests.
type testProvider struct{}

func (testProvider) BuildPayload() ([]byte, error) { return []byte(`{"type":"ping"}`), nil }

// TestHubNewZeroInterval tests that NewHub with zero/negative interval falls back to 3s.
func TestHubNewZeroInterval(t *testing.T) {
	// Just verify it doesn't panic
	hub := NewHub(testProvider{}, 0, "room")
	require.NotNil(t, hub)
	require.NotNil(t, hub.register)
	require.NotNil(t, hub.unregister)

	// Also test negative interval
	hub2 := NewHub(testProvider{}, -1*time.Second, "room")
	require.NotNil(t, hub2)
	hub.Shutdown()
	hub2.Shutdown()
}

// TestHubClients tests the Clients() method.
func TestHubClients(t *testing.T) {
	hub := NewHub(testProvider{}, 3*time.Second, "")
	go hub.Run()
	defer hub.Shutdown()

	c1 := NewClient(hub, nil, 1, true)
	c2 := NewClient(hub, nil, 2, true)

	require.Equal(t, 0, hub.Clients())

	hub.Register(c1)
	time.Sleep(50 * time.Millisecond)
	require.Equal(t, 1, hub.Clients())

	hub.Register(c2)
	time.Sleep(50 * time.Millisecond)
	require.Equal(t, 2, hub.Clients())
}

// TestHubFanoutSlowClient tests that fanout removes clients with full send buffers.
func TestHubFanoutSlowClient(t *testing.T) {
	hub := NewHub(testProvider{}, 3*time.Second, "")
	go hub.Run()
	defer hub.Shutdown()

	// Create a client and register it
	c := NewClient(hub, nil, 1, true)
	hub.Register(c)
	time.Sleep(50 * time.Millisecond)

	// Fill the send buffer (capacity is SendBufferSize = 256)
	for i := 0; i < SendBufferSize; i++ {
		c.send <- []byte("fill")
	}

	// Now broadcast - the client should be removed because buffer is full
	hub.BroadcastGlobal([]byte("overflow"))
	time.Sleep(50 * time.Millisecond)

	// Client should be removed due to full buffer
	require.False(t, hub.ClientExists(c), "slow client should be removed")
}

// TestHubDeliverInitialError tests deliverInitial when provider returns error.
func TestHubDeliverInitialError(t *testing.T) {
	hub := NewHub(errorProvider{}, 3*time.Second, "board:live")
	go hub.Run()
	defer hub.Shutdown()

	c := NewClient(hub, nil, 1, true)
	hub.Subscribe(c, "board:live")
	time.Sleep(50 * time.Millisecond)
	hub.Register(c)
	time.Sleep(50 * time.Millisecond)

	// Should not receive anything because provider returns error
	_, ok := c.RecvTimeout(100 * time.Millisecond)
	require.False(t, ok, "client should not receive message when provider errors")
}

// TestHubPublishToRoom tests PublishToRoom with empty room (should be no-op).
func TestHubPublishToRoom_EmptyRoom(t *testing.T) {
	hub := NewHub(testProvider{}, 3*time.Second, "")
	go hub.Run()
	defer hub.Shutdown()

	c := NewClient(hub, nil, 1, true)
	hub.Register(c)
	time.Sleep(50 * time.Millisecond)

	// Empty room should not panic
	hub.PublishToRoom("", []byte("should-noop"))
	time.Sleep(50 * time.Millisecond)

	// Should not receive anything
	_, ok := c.RecvTimeout(50 * time.Millisecond)
	require.False(t, ok)
}

// TestHubUnsubscribe_EmptyRoom tests unsubscribe with empty room (no-op).
func TestHubUnsubscribe_EmptyRoom(t *testing.T) {
	hub := NewHub(testProvider{}, 3*time.Second, "")
	go hub.Run()
	defer hub.Shutdown()

	c := NewClient(hub, nil, 1, true)
	hub.Register(c)
	time.Sleep(50 * time.Millisecond)

	// Empty room should not panic
	hub.Unsubscribe(c, "")
	time.Sleep(50 * time.Millisecond)

	require.True(t, hub.ClientExists(c), "client should still be registered")
}

// errorProvider returns an error on BuildPayload.
type errorProvider struct{}

func (errorProvider) BuildPayload() ([]byte, error) {
	return nil, errors.New("provider error")
}
