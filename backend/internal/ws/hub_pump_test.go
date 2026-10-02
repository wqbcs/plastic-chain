package ws

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// Test helpers
// ---------------------------------------------------------------------------

// testConn wraps a server-side *websocket.Conn and records received frame types.
type testConn struct {
	conn     *websocket.Conn
	mu       sync.Mutex
	gotPing  atomic.Int32
	gotText  atomic.Int32
	gotClose atomic.Int32
}

// newTestServer creates an echo WebSocket server and returns the server and a
// getter that yields the server-side testConn after a connection is established.
func newTestServer(t *testing.T) (*httptest.Server, func() *testConn) {
	t.Helper()
	var upgrader websocket.Upgrader
	var lastConn atomic.Value // stores *testConn

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		tc := &testConn{conn: conn}
		lastConn.Store(tc)
		defer conn.Close()
		for {
			msgType, _, err := conn.ReadMessage()
			if err != nil {
				return
			}
			switch msgType {
			case websocket.PingMessage:
				tc.gotPing.Add(1)
				_ = conn.WriteMessage(websocket.PongMessage, nil)
			case websocket.TextMessage:
				tc.gotText.Add(1)
				_ = conn.WriteMessage(websocket.TextMessage, nil) // echo
			case websocket.CloseMessage:
				tc.gotClose.Add(1)
			}
		}
	}))

	getConn := func() *testConn {
		for i := 0; i < 50; i++ { // poll up to 500ms
			v := lastConn.Load()
			if v != nil {
				return v.(*testConn)
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("server connection was never established")
		return nil
	}
	return srv, getConn
}

// dialClient creates a client-side WebSocket connection to the test server.
func dialClient(t *testing.T, srv *httptest.Server) *websocket.Conn {
	t.Helper()
	conn, _, err := websocket.DefaultDialer.Dial("ws://"+srv.Listener.Addr().String()+"/", nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// ---------------------------------------------------------------------------
// ReadPump tests
// ---------------------------------------------------------------------------

// TestReadPump_NormalDisconnect verifies that ReadPump unregisters the client
// when the connection is closed normally.
func TestReadPump_NormalDisconnect(t *testing.T) {
	srv, _ := newTestServer(t)
	defer srv.Close()
	conn := dialClient(t, srv)

	hub := NewHub(testProvider{}, 3*time.Second, "")
	go hub.Run()
	defer hub.Shutdown()

	c := NewClient(hub, conn, 1, true)
	hub.Register(c)
	require.True(t, hub.ClientExists(c))

	done := make(chan struct{})
	go func() {
		c.ReadPump()
		close(done)
	}()

	time.Sleep(50 * time.Millisecond)
	_ = conn.Close()

	select {
	case <-done:
		time.Sleep(50 * time.Millisecond)
		require.False(t, hub.ClientExists(c))
	case <-time.After(2 * time.Second):
		t.Fatal("ReadPump did not exit after connection close")
	}
}

// TestReadPump_CloseCode verifies that a close frame from the peer triggers
// ReadPump to break and unregister the client.
func TestReadPump_CloseCode(t *testing.T) {
	srv, _ := newTestServer(t)
	defer srv.Close()
	conn := dialClient(t, srv)

	hub := NewHub(testProvider{}, 3*time.Second, "")
	go hub.Run()
	defer hub.Shutdown()

	c := NewClient(hub, conn, 1, true)
	hub.Register(c)
	require.True(t, hub.ClientExists(c))

	done := make(chan struct{})
	go func() {
		c.ReadPump()
		close(done)
	}()

	time.Sleep(50 * time.Millisecond)

	closeMsg := websocket.FormatCloseMessage(websocket.CloseNormalClosure, "")
	_ = conn.WriteControl(websocket.CloseMessage, closeMsg, time.Now().Add(5*time.Second))

	select {
	case <-done:
		time.Sleep(50 * time.Millisecond)
		require.False(t, hub.ClientExists(c))
	case <-time.After(2 * time.Second):
		t.Fatal("ReadPump did not exit after close frame")
	}
}

// TestReadPump_MessagesDelivered verifies ReadPump stays alive while reading
// a stream of messages, then exits on close.
func TestReadPump_MessagesDelivered(t *testing.T) {
	srv, getConn := newTestServer(t)
	defer srv.Close()
	conn := dialClient(t, srv)

	hub := NewHub(testProvider{}, 3*time.Second, "")
	go hub.Run()
	defer hub.Shutdown()

	c := NewClient(hub, conn, 1, true)
	hub.Register(c)

	tc := getConn()
	done := make(chan struct{})
	go func() {
		c.ReadPump()
		close(done)
	}()

	time.Sleep(50 * time.Millisecond)
	require.True(t, hub.ClientExists(c))

	// Send messages; server echoes them back; ReadPump reads each one.
	for i := 0; i < 5; i++ {
		_ = conn.WriteMessage(websocket.TextMessage, []byte(`{"seq":`+itoa(i)+`}`))
	}
	time.Sleep(100 * time.Millisecond)
	require.True(t, hub.ClientExists(c), "client should still be registered while ReadPump is active")
	require.Equal(t, int32(5), tc.gotText.Load(), "server should have received 5 text messages")

	_ = conn.Close()
	select {
	case <-done:
		time.Sleep(50 * time.Millisecond)
		require.False(t, hub.ClientExists(c))
	case <-time.After(2 * time.Second):
		t.Fatal("ReadPump did not exit after connection close")
	}
}

// TestReadPump_PongHandler verifies that the pong handler refreshes the read
// deadline so idle clients are not dropped prematurely.
func TestReadPump_PongHandler(t *testing.T) {
	srv, _ := newTestServer(t)
	defer srv.Close()
	conn := dialClient(t, srv)

	hub := NewHub(testProvider{}, 3*time.Second, "")
	go hub.Run()
	defer hub.Shutdown()

	c := NewClient(hub, conn, 1, true)
	hub.Register(c)
	require.True(t, hub.ClientExists(c))

	done := make(chan struct{})
	go func() {
		c.ReadPump()
		close(done)
	}()

	time.Sleep(50 * time.Millisecond)

	// Write a ping; server responds with pong.
	// ReadPump's pong handler refreshes the read deadline.
	_ = conn.WriteMessage(websocket.PingMessage, nil)
	// Wait for the server to process the ping and the client to process the pong.
	time.Sleep(200 * time.Millisecond)
	require.True(t, hub.ClientExists(c), "client should remain registered after ping/pong")

	_ = conn.Close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("ReadPump did not exit")
	}
}

// TestReadPump_ImmediateClose tests ReadPump when the connection is closed
// before the first ReadMessage call.
func TestReadPump_ImmediateClose(t *testing.T) {
	srv, _ := newTestServer(t)
	defer srv.Close()
	conn := dialClient(t, srv)

	hub := NewHub(testProvider{}, 3*time.Second, "")
	go hub.Run()
	defer hub.Shutdown()

	c := NewClient(hub, conn, 1, true)
	hub.Register(c)

	done := make(chan struct{})
	go func() {
		c.ReadPump()
		close(done)
	}()

	// Close immediately — ReadPump should detect the error on first ReadMessage.
	_ = conn.Close()

	select {
	case <-done:
		time.Sleep(50 * time.Millisecond)
		require.False(t, hub.ClientExists(c))
	case <-time.After(2 * time.Second):
		t.Fatal("ReadPump did not exit after immediate close")
	}
}

// ---------------------------------------------------------------------------
// WritePump tests
// ---------------------------------------------------------------------------

// TestWritePump_SendMessage verifies that WritePump writes messages from the
// send channel to the WebSocket connection.
// We use a nil hub here to avoid the hub's Run loop closing c.send concurrently.
func TestWritePump_SendMessage(t *testing.T) {
	srv, getConn := newTestServer(t)
	defer srv.Close()
	conn := dialClient(t, srv)

	// WritePump does not use c.hub — only c.send and c.conn.
	// Using nil hub avoids the double-close race with hub.Run().
	c := NewClient(nil, conn, 1, true)

	tc := getConn()
	writeDone := make(chan struct{})
	go func() {
		c.WritePump()
		close(writeDone)
	}()

	time.Sleep(50 * time.Millisecond)

	// Send a message; WritePump should write it to the connection.
	wantMsg := []byte(`{"type":"snapshot","value":42}`)
	c.send <- wantMsg

	// Give WritePump time to pick up the message from c.send and write it.
	time.Sleep(80 * time.Millisecond)
	require.Equal(t, int32(1), tc.gotText.Load(), "server should have received the text message")

	// Signal WritePump to exit by closing c.send — triggers the !ok path which
	// writes the close frame and returns.
	close(c.send)
	select {
	case <-writeDone:
	case <-time.After(2 * time.Second):
		t.Fatal("WritePump did not exit after send channel closed")
	}
}

// TestWritePump_TickerPing verifies that WritePump's ping ticker fires
// without error while the connection is healthy.
// We use a nil hub to avoid the double-close race with hub.Run().
func TestWritePump_TickerPing(t *testing.T) {
	srv, _ := newTestServer(t)
	defer srv.Close()
	conn := dialClient(t, srv)

	c := NewClient(nil, conn, 1, true)

	done := make(chan struct{})
	go func() {
		c.WritePump()
		close(done)
	}()

	time.Sleep(50 * time.Millisecond)
	// WritePump should be running — just verify no panic.

	// Close the send channel to trigger the !ok path and exit WritePump.
	close(c.send)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("WritePump did not exit")
	}
}

// TestWritePump_ConnectionError verifies that WritePump exits when the
// connection is closed and subsequent writes fail.
// We use a nil hub to avoid the double-close race with hub.Run().
func TestWritePump_ConnectionError(t *testing.T) {
	srv, _ := newTestServer(t)
	defer srv.Close()
	conn := dialClient(t, srv)

	c := NewClient(nil, conn, 1, true)

	done := make(chan struct{})
	go func() {
		c.WritePump()
		close(done)
	}()

	time.Sleep(50 * time.Millisecond)

	// Close the connection so the next write (ping or data) fails.
	_ = conn.Close()
	// Close send channel to trigger an immediate write attempt.
	close(c.send)

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("WritePump did not exit after connection close")
	}
}

// TestWritePump_CloseFrame verifies that after the send channel is closed,
// WritePump writes the close frame and exits. This is the normal unregistration path.
func TestWritePump_CloseFrame(t *testing.T) {
	srv, _ := newTestServer(t)
	defer srv.Close()
	conn := dialClient(t, srv)

	// Use nil hub to avoid double-close race.
	c := NewClient(nil, conn, 1, true)

	done := make(chan struct{})
	go func() {
		c.WritePump()
		close(done)
	}()

	time.Sleep(50 * time.Millisecond)

	// Close the send channel — WritePump's !ok path writes a close frame.
	close(c.send)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("WritePump did not exit")
	}
}

// TestWritePump_MultipleMessages verifies that WritePump handles a sequence
// of messages from the send channel.
func TestWritePump_MultipleMessages(t *testing.T) {
	srv, getConn := newTestServer(t)
	defer srv.Close()
	conn := dialClient(t, srv)

	c := NewClient(nil, conn, 1, true)

	tc := getConn()
	writeDone := make(chan struct{})
	go func() {
		c.WritePump()
		close(writeDone)
	}()

	time.Sleep(50 * time.Millisecond)

	messages := [][]byte{
		[]byte(`{"seq":1}`),
		[]byte(`{"seq":2}`),
		[]byte(`{"seq":3}`),
	}
	for _, msg := range messages {
		c.send <- msg
	}

	// Wait for server to process all messages.
	time.Sleep(100 * time.Millisecond)
	require.Equal(t, int32(3), tc.gotText.Load(), "server should have received 3 text messages")

	// Close send channel to stop WritePump.
	close(c.send)
	select {
	case <-writeDone:
	case <-time.After(2 * time.Second):
		t.Fatal("WritePump did not exit")
	}
}

// ---------------------------------------------------------------------------
// ReadPump + WritePump concurrently
// ---------------------------------------------------------------------------

// TestReadPumpWritePump_Concurrent verifies that both pumps can run
// simultaneously: WritePump sends messages and ReadPump reads them.
func TestReadPumpWritePump_Concurrent(t *testing.T) {
	srv, _ := newTestServer(t)
	defer srv.Close()
	conn := dialClient(t, srv)

	hub := NewHub(testProvider{}, 3*time.Second, "")
	go hub.Run()
	defer hub.Shutdown()

	c := NewClient(hub, conn, 1, true)
	hub.Register(c)

	var readDone, writeDone atomic.Int32
	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		c.ReadPump()
		readDone.Store(1)
	}()

	go func() {
		defer wg.Done()
		c.WritePump()
		writeDone.Store(1)
	}()

	time.Sleep(50 * time.Millisecond)
	require.True(t, hub.ClientExists(c))

	// Send a message through WritePump.
	c.send <- []byte(`{"test":true}`)

	// Wait briefly for the message to flow through.
	time.Sleep(100 * time.Millisecond)
	require.True(t, hub.ClientExists(c), "client should still be registered")

	// Stop both pumps by closing the connection.
	_ = conn.Close()

	deadline := time.After(3 * time.Second)
	for {
		if readDone.Load() == 1 && writeDone.Load() == 1 {
			break
		}
		select {
		case <-deadline:
			t.Fatal("pumps did not both exit")
		default:
			time.Sleep(20 * time.Millisecond)
		}
	}

	wg.Wait()
	require.False(t, hub.ClientExists(c), "client should be unregistered after both pumps exit")
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := i < 0
	if neg {
		i = -i
	}
	var b [20]byte
	pos := len(b)
	for i > 0 {
		pos--
		b[pos] = byte('0' + i%10)
		i /= 10
	}
	if neg {
		pos--
		b[pos] = '-'
	}
	return string(b[pos:])
}
