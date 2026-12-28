package ws

import (
	"log"
	"strconv"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = (pongWait * 9) / 10
	maxMessageSize = 1 << 10
	// SendBufferSize is the per-client outbound buffer; a full buffer signals a
	// slow/dead client that the hub should drop.
	SendBufferSize = 256
)

// SnapshotProvider builds the periodic broadcast payload (already-marshaled JSON).
// Keeping the hub agnostic to the payload shape lets the dashboard handler adapt
// any service without coupling ws to the service package.
type SnapshotProvider interface {
	BuildPayload() ([]byte, error)
}

// Client is a single WebSocket connection managed by the Hub.
type Client struct {
	hub           *Hub
	conn          *websocket.Conn
	send          chan []byte
	UserID        uint64
	Authenticated bool
	// rooms records the room names this client is subscribed to. It mirrors the
	// hub.rooms index so cleanup on disconnect is O(rooms) instead of O(clients).
	rooms map[string]bool
}

// NewClient builds a Client bound to a hub and an upgraded connection.
func NewClient(hub *Hub, conn *websocket.Conn, userID uint64, authenticated bool) *Client {
	return &Client{
		hub:           hub,
		conn:          conn,
		send:          make(chan []byte, SendBufferSize),
		UserID:        userID,
		Authenticated: authenticated,
		rooms:         make(map[string]bool),
	}
}

// Hub maintains the set of active clients, optional rooms, and broadcasts
// snapshots to them. In R12 (Q2) the hub gained a room model so the same
// in-process instance can fan out a leaderboard snapshot to a "board:live"
// room while still delivering targeted, per-user notifications to "user:{id}"
// rooms. Backward compatible with the original global broadcast used by the
// ops dashboard: when defaultRoom == "" the periodic tick broadcasts to every
// connected client.
type Hub struct {
	// mu 保护 clients/rooms 及 Client.rooms。
	// 设计本意是「map 只在 Run goroutine 内读写」（publishReq 注释），
	// 但 GetRoom/ClientExists/RemoveFromRoom 等 Exposed-for-testing 方法
	// 会被测试 goroutine 直接调用，与 Run 的 map 写并发 —— 产生真实数据竞争
	// （go test -race: GetRoom 读 vs RemoveFromRoom 删）。
	// 规则：任何 map 访问都必须持锁；持锁期间只做非阻塞操作
	// （map 读写与 select/default 的非阻塞 channel 发送），避免死锁。
	mu          sync.RWMutex
	clients     map[*Client]bool
	rooms       map[string]map[*Client]bool
	register    chan *Client
	unregister  chan *Client
	broadcast   chan []byte
	publish     chan *publishReq
	subscribe   chan *roomAction
	unsubscribe chan *roomAction
	provider    SnapshotProvider
	interval    time.Duration
	defaultRoom string
	done        chan struct{}

	// 快照构建失败的留痕状态。只在 Run goroutine 内读写，无需加锁。
	// failCount 是「自上次打印以来失败了几次」：中间那些被限频吞掉的失败不会白吞，
	// 下次打印时会把累计次数一起说出来。
	failCount   int
	lastFailLog time.Time
}

// publishReq is a room-targeted payload handed to the Run loop via channel so
// all map mutations happen in the single hub goroutine (no mutex needed).
type publishReq struct {
	room    string
	payload []byte
}

// roomAction subscribes or unsubscribes a client from a room.
type roomAction struct {
	client *Client
	room   string
}

// NewHub creates a Hub that pulls snapshots from provider every interval and
// fans them out to defaultRoom ("" means broadcast to all clients). A
// non-positive interval falls back to a 3s default.
func NewHub(provider SnapshotProvider, interval time.Duration, defaultRoom string) *Hub {
	if interval <= 0 {
		interval = 3 * time.Second
	}
	return &Hub{
		clients:     make(map[*Client]bool),
		rooms:       make(map[string]map[*Client]bool),
		register:    make(chan *Client),
		unregister:  make(chan *Client),
		broadcast:   make(chan []byte, 1),
		publish:     make(chan *publishReq, 16),
		subscribe:   make(chan *roomAction, 16),
		unsubscribe: make(chan *roomAction, 16),
		provider:    provider,
		interval:    interval,
		defaultRoom: defaultRoom,
		done:        make(chan struct{}),
	}
}

// Run starts the hub event loop. Call it exactly once, typically via `go hub.Run()`.
func (h *Hub) Run() {
	ticker := time.NewTicker(h.interval)
	defer ticker.Stop()
	for {
		select {
		case client := <-h.register:
			h.mu.Lock()
			h.clients[client] = true
			// Only deliver an immediate snapshot to clients that belong to the
			// default (ticker) room — e.g. the live board. Targeted notification
			// clients should not receive a leaderboard frame on connect.
			inDefault := h.defaultRoom != "" && client.rooms[h.defaultRoom]
			h.mu.Unlock()
			if inDefault {
				h.deliverInitial(client)
			}
		case client := <-h.unregister:
			h.mu.RLock()
			_, ok := h.clients[client]
			h.mu.RUnlock()
			if ok {
				h.RemoveFromRooms(client)
				h.mu.Lock()
				delete(h.clients, client)
				h.mu.Unlock()
				close(client.send)
			}
		case action := <-h.subscribe:
			h.addToRoom(action.client, action.room)
		case action := <-h.unsubscribe:
			h.RemoveFromRoom(action.client, action.room)
		case payload := <-h.broadcast:
			h.fanoutAll(payload)
		case req := <-h.publish:
			h.fanoutRoom(req.room, req.payload)
		case <-ticker.C:
			payload, err := h.provider.BuildPayload()
			if err != nil {
				// Provider failures must never stop the broadcast loop —— 但也不能
				// 静默：过去这里只有一句 continue，于是某个聚合报错时，所有客户端
				// 都表现为「连上了、握手成功、永远收不到帧」（前端就是骨架屏不消失），
				// 而服务端日志一片安静，排查时只能靠猜。失败必须留痕，且按分钟限频，
				// 避免 3s 一次的报错把日志刷满。
				h.logBuildFailure(err)
				continue
			}
			if h.defaultRoom != "" {
				h.publish <- &publishReq{room: h.defaultRoom, payload: payload}
			} else {
				h.broadcast <- payload
			}
		case <-h.done:
			h.mu.Lock()
			for client := range h.clients {
				close(client.send)
				delete(h.clients, client)
			}
			h.mu.Unlock()
			return
		}
	}
}

// logBuildFailure 记录一次快照构建失败，按分钟限频。
// 只在 Run goroutine 内调用。
func (h *Hub) logBuildFailure(err error) {
	h.failCount++
	now := time.Now()
	if !h.lastFailLog.IsZero() && now.Sub(h.lastFailLog) < time.Minute {
		return
	}
	log.Printf("[ws] 快照构建失败（自上次打印起 %d 次）：%v", h.failCount, err)
	h.failCount = 0
	h.lastFailLog = now
}

// fanoutAll delivers payload to every connected client.
func (h *Hub) fanoutAll(payload []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.fanoutLocked(payload, h.clients)
}

// fanoutRoom delivers payload to every client currently in room.
func (h *Hub) fanoutRoom(room string, payload []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.fanoutLocked(payload, h.rooms[room])
}

// fanoutLocked writes payload to every client in the supplied set, dropping a
// client whose send buffer is full (slow/dead client protection).
// 调用方必须已持有 h.mu；函数内只做非阻塞发送，不会死锁。
func (h *Hub) fanoutLocked(payload []byte, set map[*Client]bool) {
	for client := range set {
		select {
		case client.send <- payload:
		default:
			close(client.send)
			h.removeFromRoomsLocked(client)
			delete(h.clients, client)
		}
	}
}

// deliverInitial pushes a fresh snapshot to a newly connected client so it
// renders immediately instead of waiting for the next tick.
func (h *Hub) deliverInitial(client *Client) {
	payload, err := h.provider.BuildPayload()
	if err != nil {
		return
	}
	select {
	case client.send <- payload:
	default:
	}
}

// Register adds a client to the hub.
func (h *Hub) Register(client *Client) {
	h.register <- client
}

// Unregister removes a client from the hub.
func (h *Hub) Unregister(client *Client) {
	h.unregister <- client
}

// Subscribe adds a client to a room. Safe to call from any goroutine (marshaled
// to the Run loop via channel).
func (h *Hub) Subscribe(c *Client, room string) {
	if room == "" {
		return
	}
	h.subscribe <- &roomAction{client: c, room: room}
}

// Unsubscribe removes a client from a room.
func (h *Hub) Unsubscribe(c *Client, room string) {
	if room == "" {
		return
	}
	h.unsubscribe <- &roomAction{client: c, room: room}
}

// PublishToRoom delivers payload to every client currently in room.
func (h *Hub) PublishToRoom(room string, payload []byte) {
	if room == "" {
		return
	}
	h.publish <- &publishReq{room: room, payload: payload}
}

// PublishToUser is a convenience for the per-user notification room.
func (h *Hub) PublishToUser(uid uint64, payload []byte) {
	h.PublishToRoom("user:"+strconv.FormatUint(uid, 10), payload)
}

// Recv is a test-only helper that drains one message from a client's outbound
// channel without a live WebSocket connection. It exists so hub_test can
// assert room-isolation behavior without wiring a real *websocket.Conn.
func (c *Client) Recv() ([]byte, bool) {
	msg, ok := <-c.send
	return msg, ok
}

// RecvTimeout is a test-only helper that waits up to d for one outbound message
// and reports whether one arrived. It avoids leaking a blocked goroutine reading
// c.send when no message is expected (room-isolation assertions).
func (c *Client) RecvTimeout(d time.Duration) ([]byte, bool) {
	select {
	case msg, ok := <-c.send:
		return msg, ok
	case <-time.After(d):
		return nil, false
	}
}

// BroadcastGlobal delivers payload to every connected client regardless of room.
func (h *Hub) BroadcastGlobal(payload []byte) {
	h.broadcast <- payload
}

func (h *Hub) addToRoom(c *Client, room string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.rooms[room]; !ok {
		h.rooms[room] = make(map[*Client]bool)
	}
	h.rooms[room][c] = true
	c.rooms[room] = true
}

// RemoveFromRoom removes a client from a specific room and cleans up empty rooms.
// Exposed for testing.
func (h *Hub) RemoveFromRoom(c *Client, room string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.removeFromRoomLocked(c, room)
}

// removeFromRoomLocked 是 RemoveFromRoom 的无锁内部版：调用方必须已持有 h.mu。
func (h *Hub) removeFromRoomLocked(c *Client, room string) {
	if set, ok := h.rooms[room]; ok {
		if _, present := set[c]; present {
			delete(set, c)
			if len(set) == 0 {
				delete(h.rooms, room)
			}
		}
	}
	delete(c.rooms, room)
}

// RemoveFromRooms drops a client from every room it joined.
// Exposed for testing.
func (h *Hub) RemoveFromRooms(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.removeFromRoomsLocked(c)
}

// removeFromRoomsLocked 是 RemoveFromRooms 的无锁内部版：调用方必须已持有 h.mu。
func (h *Hub) removeFromRoomsLocked(c *Client) {
	for room := range c.rooms {
		if set, ok := h.rooms[room]; ok {
			if _, present := set[c]; present {
				delete(set, c)
				if len(set) == 0 {
					delete(h.rooms, room)
				}
			}
		}
	}
	c.rooms = make(map[string]bool)
}

// Shutdown stops the hub event loop and closes every client channel.
func (h *Hub) Shutdown() {
	close(h.done)
}

// ClientExists reports whether the given client is currently registered.
// Exposed for testing.
func (h *Hub) ClientExists(c *Client) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	_, ok := h.clients[c]
	return ok
}

// Clients returns the number of registered clients. Exposed for testing.
func (h *Hub) Clients() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

// ClientInRoom reports whether the given client is a member of the room.
// Exposed for testing.
func (h *Hub) ClientInRoom(c *Client, room string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if set, ok := h.rooms[room]; ok {
		_, ok := set[c]
		return ok
	}
	return false
}

// GetRoom reports whether a room exists in the hub and returns its client set.
// Exposed for testing.
func (h *Hub) GetRoom(room string) (bool, map[*Client]bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	set, ok := h.rooms[room]
	return ok, set
}

// ReadPump pumps incoming frames and detects client disconnection. The pong
// handler refreshes the read deadline so idle-but-alive clients are not dropped.
func (c *Client) ReadPump() {
	defer func() {
		c.hub.Unregister(c)
		_ = c.conn.Close()
	}()
	c.conn.SetReadLimit(maxMessageSize)
	_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(pongWait))
	})
	for {
		if _, _, err := c.conn.ReadMessage(); err != nil {
			break
		}
	}
}

// WritePump writes queued snapshots and periodic ping frames to the client.
// A write error or a closed send channel terminates the pump, which in turn
// triggers ReadPump's cleanup via Unregister.
func (c *Client) WritePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		_ = c.conn.Close()
	}()
	for {
		select {
		case message, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			w, err := c.conn.NextWriter(websocket.TextMessage)
			if err != nil {
				return
			}
			if _, err := w.Write(message); err != nil {
				return
			}
			if err := w.Close(); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
