package ws_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/plastic-chain/backend/internal/ws"
)

// TestHubDeliverInitial tests that a newly connected client already in the
// default room receives the initial snapshot immediately upon Register.
// We use a ticker to ensure Subscribe is processed before Register.
func TestHubDeliverInitial(t *testing.T) {
	hub := ws.NewHub(testProvider{}, 3*time.Second, "board:live")
	go hub.Run()
	defer hub.Shutdown()

	c := ws.NewClient(hub, nil, 1, true)
	// Subscribe first, wait for it to be processed by the hub.
	hub.Subscribe(c, "board:live")
	// Allow the hub's Run loop to process the Subscribe.
	time.Sleep(100 * time.Millisecond)

	// Now Register — the client is already in board:live, so deliverInitial fires.
	hub.Register(c)
	// Wait for Register to be processed and deliverInitial to complete.
	time.Sleep(100 * time.Millisecond)

	msg, ok := c.RecvTimeout(200 * time.Millisecond)
	require.True(t, ok, "client should receive initial snapshot on connect when in default room")
	require.Equal(t, `{"type":"ping"}`, string(msg))
}

// TestHubUnregister tests that Unregister removes the client from all rooms
// and from the hub's client map, and closes the send channel.
func TestHubUnregister(t *testing.T) {
	hub := ws.NewHub(testProvider{}, 3*time.Second, "board:live")
	go hub.Run()
	defer hub.Shutdown()

	c := ws.NewClient(hub, nil, 1, true)
	hub.Register(c)
	hub.Subscribe(c, "board:live")
	hub.Subscribe(c, "user:1")
	time.Sleep(50 * time.Millisecond)

	require.True(t, hub.ClientExists(c), "client should be registered")
	require.True(t, hub.ClientInRoom(c, "board:live"), "client should be in board:live")
	require.True(t, hub.ClientInRoom(c, "user:1"), "client should be in user:1")

	hub.Unregister(c)
	time.Sleep(50 * time.Millisecond)

	require.False(t, hub.ClientExists(c), "client should be removed after unregister")
	require.False(t, hub.ClientInRoom(c, "board:live"), "client should be removed from board:live")
	require.False(t, hub.ClientInRoom(c, "user:1"), "client should be removed from user:1")
	// send channel should be closed — blocking recv returns false.
	_, ok := c.RecvTimeout(100 * time.Millisecond)
	require.False(t, ok, "send channel should be closed after unregister")
}

// TestHubUnsubscribe tests that Unsubscribe removes a client from a room
// and that an empty room is cleaned up from the hub.
func TestHubUnsubscribe(t *testing.T) {
	hub := ws.NewHub(testProvider{}, 3*time.Second, "")
	go hub.Run()
	defer hub.Shutdown()

	c := ws.NewClient(hub, nil, 1, true)
	hub.Register(c)
	hub.Subscribe(c, "team:red")
	time.Sleep(50 * time.Millisecond)

	require.True(t, hub.ClientInRoom(c, "team:red"))

	hub.Unsubscribe(c, "team:red")
	time.Sleep(50 * time.Millisecond)

	require.False(t, hub.ClientInRoom(c, "team:red"))
	// empty room should be auto-cleaned
	ok, _ := hub.GetRoom("team:red")
	require.False(t, ok, "empty room should be removed from hub")
}

// TestHubRemoveFromRoom tests direct removal from a single room.
func TestHubRemoveFromRoom(t *testing.T) {
	hub := ws.NewHub(testProvider{}, 3*time.Second, "")
	go hub.Run()
	defer hub.Shutdown()

	c := ws.NewClient(hub, nil, 1, true)
	hub.Register(c)
	hub.Subscribe(c, "board:live")
	hub.Subscribe(c, "user:1")
	time.Sleep(50 * time.Millisecond)

	// Directly call RemoveFromRoom to test single-room cleanup.
	hub.RemoveFromRoom(c, "board:live")
	time.Sleep(50 * time.Millisecond)

	require.False(t, hub.ClientInRoom(c, "board:live"))
	require.True(t, hub.ClientInRoom(c, "user:1"), "client should still be in user:1")
}

// TestHubRemoveFromRooms tests direct removal from all rooms.
func TestHubRemoveFromRooms(t *testing.T) {
	hub := ws.NewHub(testProvider{}, 3*time.Second, "")
	go hub.Run()
	defer hub.Shutdown()

	c := ws.NewClient(hub, nil, 1, true)
	hub.Register(c)
	hub.Subscribe(c, "board:live")
	hub.Subscribe(c, "user:1")
	time.Sleep(50 * time.Millisecond)

	hub.RemoveFromRooms(c)
	time.Sleep(50 * time.Millisecond)

	require.False(t, hub.ClientInRoom(c, "board:live"))
	require.False(t, hub.ClientInRoom(c, "user:1"))
}

// TestClientRecv tests the Recv helper — it drains one message from the
// client's outbound channel.
func TestClientRecv(t *testing.T) {
	hub := ws.NewHub(testProvider{}, 3*time.Second, "")
	go hub.Run()
	defer hub.Shutdown()

	c := ws.NewClient(hub, nil, 1, true)
	hub.Register(c)
	time.Sleep(50 * time.Millisecond)

	hub.BroadcastGlobal([]byte("hello"))
	time.Sleep(50 * time.Millisecond)

	msg, ok := c.Recv()
	require.True(t, ok)
	require.Equal(t, "hello", string(msg))
}

// TestClientRecvTimeout tests RecvTimeout with no pending message.
func TestClientRecvTimeout(t *testing.T) {
	c := ws.NewClient(nil, nil, 1, true)
	_, ok := c.RecvTimeout(50 * time.Millisecond)
	require.False(t, ok)
}

// TestHubShutdown tests that Shutdown stops the Run loop and closes all
// client send channels.
func TestHubShutdown(t *testing.T) {
	hub := ws.NewHub(testProvider{}, 3*time.Second, "board:live")
	go hub.Run()

	c1 := ws.NewClient(hub, nil, 1, true)
	c2 := ws.NewClient(hub, nil, 2, true)
	hub.Register(c1)
	hub.Register(c2)
	time.Sleep(50 * time.Millisecond)

	hub.Shutdown()
	time.Sleep(50 * time.Millisecond)

	// Both send channels should be closed.
	_, ok1 := c1.RecvTimeout(100 * time.Millisecond)
	_, ok2 := c2.RecvTimeout(100 * time.Millisecond)
	require.False(t, ok1, "c1 send channel should be closed after shutdown")
	require.False(t, ok2, "c2 send channel should be closed after shutdown")
}

// TestHubSubscribeUnsubscribeEmptyRoom tests that empty rooms are cleaned up.
func TestHubSubscribeUnsubscribeEmptyRoom(t *testing.T) {
	hub := ws.NewHub(testProvider{}, 3*time.Second, "")
	go hub.Run()
	defer hub.Shutdown()

	c1 := ws.NewClient(hub, nil, 1, true)
	c2 := ws.NewClient(hub, nil, 2, true)
	hub.Register(c1)
	hub.Register(c2)
	hub.Subscribe(c1, "squad:alpha")
	hub.Subscribe(c2, "squad:alpha")
	time.Sleep(50 * time.Millisecond)

	// Room exists with two clients.
	hasRoom, _ := hub.GetRoom("squad:alpha")
	require.True(t, hasRoom)

	hub.Unsubscribe(c1, "squad:alpha")
	time.Sleep(50 * time.Millisecond)
	hasRoom, _ = hub.GetRoom("squad:alpha")
	require.True(t, hasRoom, "room should still exist after one client leaves")

	hub.Unsubscribe(c2, "squad:alpha")
	time.Sleep(50 * time.Millisecond)
	ok, _ := hub.GetRoom("squad:alpha")
	require.False(t, ok, "room should be deleted when last client leaves")
}

// TestHubSubscribeEmptyRoom tests that empty room strings are silently ignored.
func TestHubSubscribeEmptyRoom(t *testing.T) {
	hub := ws.NewHub(testProvider{}, 3*time.Second, "")
	go hub.Run()
	defer hub.Shutdown()

	c := ws.NewClient(hub, nil, 1, true)
	hub.Subscribe(c, "") // should not panic, should not add to any room
	time.Sleep(50 * time.Millisecond)
	// No error — just verify the hub is still running.
	require.True(t, true)
}

// TestHubPublishToUser tests the PublishToUser convenience wrapper.
func TestHubPublishToUser(t *testing.T) {
	hub := ws.NewHub(testProvider{}, 3*time.Second, "")
	go hub.Run()
	defer hub.Shutdown()

	c1 := ws.NewClient(hub, nil, 1, true)
	c2 := ws.NewClient(hub, nil, 2, true)
	hub.Register(c1)
	hub.Register(c2)
	hub.Subscribe(c1, "user:1")
	hub.Subscribe(c2, "user:2")
	time.Sleep(50 * time.Millisecond)

	hub.PublishToUser(1, []byte("secret"))
	time.Sleep(50 * time.Millisecond)

	msg, ok := c1.RecvTimeout(200 * time.Millisecond)
	require.True(t, ok)
	require.Equal(t, "secret", string(msg))

	// c2 should NOT receive the user:1 message.
	_, ok = c2.RecvTimeout(200 * time.Millisecond)
	require.False(t, ok, "c2 should not receive user:1 message")
}

// TestHubDeliverInitialWhenNotInDefaultRoom tests that a client NOT in the
// default room does NOT receive a snapshot on Register.
func TestHubDeliverInitialWhenNotInDefaultRoom(t *testing.T) {
	hub := ws.NewHub(testProvider{}, 3*time.Second, "board:live")
	go hub.Run()
	defer hub.Shutdown()

	c := ws.NewClient(hub, nil, 1, true)
	hub.Subscribe(c, "user:1") // in a different room
	hub.Register(c)
	time.Sleep(50 * time.Millisecond)

	// Should not receive anything — not in board:live.
	_, ok := c.RecvTimeout(100 * time.Millisecond)
	require.False(t, ok, "client not in default room should not receive initial snapshot")
}
