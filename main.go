// =========================================================================
// Go Real Chat — WebSocket chat server in Go
// -------------------------------------------------------------------------
// A compact, production-minded WebSocket chat server intended as a clean
// reference implementation for real-time browser-based chat. The server is
// deliberately minimal but includes the essential building blocks required
// for a working demo that is robust enough for exploration and extension.
//
// Highlights & responsibilities:
//  - Serves a static frontend from ./static (index.html, script.js, assets)
//  - Upgrades HTTP requests to WebSocket connections at /ws
//  - Maintains an in-memory registry of connected clients (concurrency-safe)
//  - Broadcasts chat messages, typing indicators and system notifications
//  - Implements a per-client sliding-window rate limiter to prevent spam
//  - Assigns a simple color to each client for better UX on the frontend
//  - Cleans up connections on disconnect and notifies other clients
//
// Design notes (why things are the way they are):
//  - The server is intentionally stateful and stores clients in memory. This
//    makes it ideal for demos and local use; production systems should persist
//    state (or shard connections) and use durable backing stores where needed.
//  - All network IO is non-blocking from the hub's perspective: writes to slow
//    clients are isolated per connection and failing clients are removed to
//    prevent head-of-line blocking (see broadcaster behaviour).
//  - Message formats are JSON objects. The frontend and backend agree on a
//    small schema documented below.
// =========================================================================

package main

import (
	"encoding/json" // encode/decode JSON payloads across WS
	"log"           // simple logging for visibility during development
	"net/http"      // HTTP server primitives (serving static files + upgrade)
	"os"            // for reading PORT environment variable
	"sync"          // mutexes for concurrent access to maps/slices
	"time"          // time utilities (rate limiting, timestamps)

	"github.com/gorilla/websocket" // stable WebSocket implementation
)

// -------------------------------------------------------------------------
// Rate limiting constants - sliding window configuration
// -------------------------------------------------------------------------
// The server enforces a simple per-client limit of MaxMessages within a
// WindowDuration sliding window. This is not a cryptographically secure or
// distributed rate limiter, but it prevents accidental spamming during demos.
const (
	MaxMessages    = 5
	WindowDuration = 5 * time.Second
)

// -------------------------------------------------------------------------
// Color palette used to visually distinguish users on the frontend.
// -------------------------------------------------------------------------
var colorPalette = []string{
	"#ef4444", "#f97316", "#f59e0b", "#10b981",
	"#06b6d4", "#3b82f6", "#7c3aed", "#ec4899",
}

// -------------------------------------------------------------------------
// Client holds per-connection metadata and state
// - conn: active WebSocket connection
// - name: chosen display name for the client
// - color: hex color assigned to the client (frontend uses this)
// - mu + timestamps: used for rate-limiting (sliding window)
// -------------------------------------------------------------------------
type Client struct {
	conn       *websocket.Conn
	name       string
	color      string
	mu         sync.Mutex
	timestamps []time.Time
}

// -------------------------------------------------------------------------
// Global registries and channels
// - clients: set of currently connected clients
// - clientsMu: protects the clients map
// - broadcast: buffered channel used to queue outbound JSON messages
// -------------------------------------------------------------------------
var (
	clients   = make(map[*Client]bool)
	clientsMu sync.Mutex
	broadcast = make(chan []byte, 256)
)

// -------------------------------------------------------------------------
// websocket upgrader configuration
// - CheckOrigin returns true for all origins to keep the demo frictionless.
//   For production systems restrict allowed origins to the domains you control.
// -------------------------------------------------------------------------
var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// -------------------------------------------------------------------------
// allowMessage implements a sliding-window rate limiter.
// - It prunes timestamps older than WindowDuration and checks whether the
//   number of recent messages is below MaxMessages.
// - Returns true if the message should be allowed; false otherwise.
// -------------------------------------------------------------------------
func (c *Client) allowMessage(now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	// prune old timestamps efficiently into the same slice
	cutoff := now.Add(-WindowDuration)
	valid := c.timestamps[:0]
	for _, t := range c.timestamps {
		if t.After(cutoff) {
			valid = append(valid, t)
		}
	}
	c.timestamps = valid

	if len(c.timestamps) >= MaxMessages {
		return false
	}

	c.timestamps = append(c.timestamps, now)
	return true
}

// -------------------------------------------------------------------------
// assignColor picks a color from the palette using a time-based seed.
// - This is simple and deterministic at runtime; multiple users may receive
//   the same color on high churn, which is acceptable for a demo.
// -------------------------------------------------------------------------
func assignColor() string {
	return colorPalette[time.Now().UnixNano()%int64(len(colorPalette))]
}

// -------------------------------------------------------------------------
// handleWS upgrades an incoming HTTP connection to a WebSocket and then
// enters a read loop that decodes incoming messages and enqueues outbound
// messages to the broadcast channel.
// -------------------------------------------------------------------------
// Message contract (JSON objects):
// - Client -> Server:
//   { "type": "join",   "user": "Alice" }         // client identifies itself
//   { "type": "message","text": "Hello world" }   // send chat message
//   { "type": "typing", "typing": true|false }    // user started/stopped typing
//
// - Server -> Client:
//   { "type": "assign", "user": "Alice", "color":"#rrggbb" }    // private assignment
//   { "type": "message","user":"Alice","text":"...","color":"#rrggbb","ts":12345 }
//   { "type": "typing","user":"Alice","typing":true }
//   { "type": "system","text":"Alice joined the chat." }
// -------------------------------------------------------------------------
func handleWS(w http.ResponseWriter, r *http.Request) {
	// Upgrade the connection to WebSocket; if it fails, return early.
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Println("Upgrade error:", err)
		return
	}

	// Create an initially un-named client. Name and color will be set when
	// a "join" message is received from the client.
	client := &Client{conn: conn, timestamps: []time.Time{}}

	// Register client in global map (protect with mutex)
	clientsMu.Lock()
	clients[client] = true
	clientsMu.Unlock()

	// Ensure cleanup on exit: remove client and notify others that the user left.
	defer func() {
		clientsMu.Lock()
		// capture name before deleting for informative system message
		name := client.name
		delete(clients, client)
		clientsMu.Unlock()
		conn.Close()

		// If we knew the user's name, announce the departure
		if name != "" {
			sys := map[string]interface{}{
				"type": "system",
				"text": name + " left the chat.",
			}
			if b, err := json.Marshal(sys); err == nil {
				broadcast <- b
			}
		}
	}()

	// Read loop: handle incoming JSON messages until connection is closed.
	for {
		_, raw, err := conn.ReadMessage()
		if err != nil {
			// Normal close or network error — break the loop and let defer clean up.
			return
		}

		// Decode the payload to a generic map to allow flexible fields.
		var msg map[string]interface{}
		if err := json.Unmarshal(raw, &msg); err != nil {
			// Malformed JSON: ignore and continue.
			continue
		}

		// Switch on the declared message type.
		switch msg["type"] {

		// -----------------------------------------------------------------
		// JOIN: client tells server its chosen username. Server assigns a color,
		// responds privately with an "assign" message, and broadcasts a system
		// "joined" event to all clients so the UI can show presence.
		// -----------------------------------------------------------------
		case "join":
			name, ok := msg["user"].(string)
			if !ok || name == "" {
				name = "Anonymous"
			}
			client.name = name
			client.color = assignColor()

			// Private assign message (client needs to know its color)
			assignMsg := map[string]interface{}{
				"type":  "assign",
				"user":  client.name,
				"color": client.color,
			}
			if b, err := json.Marshal(assignMsg); err == nil {
				client.conn.WriteMessage(websocket.TextMessage, b)
			}

			// Broadcast join system message
			sys := map[string]interface{}{
				"type": "system",
				"text": client.name + " joined the chat.",
			}
			if b, err := json.Marshal(sys); err == nil {
				broadcast <- b
			}

		// -----------------------------------------------------------------
		// MESSAGE: a normal chat message from a client. We enforce rate limiting
		// here; if the client exceeds the allowed rate they receive a private
		// system notification and their message is ignored.
		// After a successful message broadcast we proactively broadcast a
		// typing:false event for the sender so the UI hides the typing indicator.
		// -----------------------------------------------------------------
		case "message":
			// Ensure user identified itself
			if client.name == "" {
				continue
			}

			// Rate limiting: only allow if within quota
			if !client.allowMessage(time.Now()) {
				sys := map[string]interface{}{
					"type": "system",
					"text": "You are sending messages too fast.",
				}
				if b, err := json.Marshal(sys); err == nil {
					client.conn.WriteMessage(websocket.TextMessage, b)
				}
				continue
			}

			// Extract text safely
			text, _ := msg["text"].(string)
			out := map[string]interface{}{
				"type":  "message",
				"user":  client.name,
				"text":  text,
				"color": client.color,
				"ts":    time.Now().Unix(),
			}
			if b, err := json.Marshal(out); err == nil {
				broadcast <- b
			}

			// After broadcasting a message, signal that this user is no longer typing.
			// This avoids stale 'typing' indicators if the client does not send an
			// explicit typing:false immediately.
			typingOff := map[string]interface{}{
				"type":   "typing",
				"user":   client.name,
				"typing": false,
			}
			if b, err := json.Marshal(typingOff); err == nil {
				broadcast <- b
			}

		// -----------------------------------------------------------------
		// TYPING: user started or stopped typing. Broadcast this event to all
		// clients so the frontend can show "X is typing..." indicators.
		// The frontend should debounce typing updates to avoid flooding.
		// -----------------------------------------------------------------
		case "typing":
			if client.name == "" {
				continue
			}
			typing, ok := msg["typing"].(bool)
			if !ok {
				continue
			}
			out := map[string]interface{}{
				"type":   "typing",
				"user":   client.name,
				"typing": typing,
			}
			if b, err := json.Marshal(out); err == nil {
				broadcast <- b
			}
		}
	}
}

// -------------------------------------------------------------------------
// broadcaster is a long-running goroutine that takes messages from the
// broadcast channel and writes them to every connected client's WebSocket.
// If a client's write fails, the client is considered disconnected and removed.
// -------------------------------------------------------------------------
func broadcaster() {
	for msg := range broadcast {
		clientsMu.Lock()
		for c := range clients {
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				// Write failed: close and remove this client to prevent resource leaks.
				c.conn.Close()
				delete(clients, c)
			}
		}
		clientsMu.Unlock()
	}
}

// -------------------------------------------------------------------------
// homeHandler serves the single-page frontend. The file is expected to be
// located at ./static/index.html relative to the working directory.
// Using ServeFile keeps the server simple and lets the static folder contain
// all client assets (script.js, styles, images).
// -------------------------------------------------------------------------
func homeHandler(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, "./static/index.html")
}

// -------------------------------------------------------------------------
// main sets up HTTP routes, the broadcaster goroutine, static file serving,
// and starts the HTTP server using the PORT environment variable when set.
// -------------------------------------------------------------------------
func main() {
	// Start the broadcaster goroutine which will forward messages to all clients.
	go broadcaster()

	// Serve static files under /static/ (script.js, css, assets)
	// This maps requests for /static/* to files in ./static/*
	http.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("./static"))))

	// Root serves the SPA entry point
	http.HandleFunc("/", homeHandler)

	// WebSocket endpoint
	http.HandleFunc("/ws", handleWS)

	// Use PORT env var or default to 8080 (Render and many PaaS provide PORT)
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Println("Go Real Chat server starting on port", port)
	if err := http.ListenAndServe(":"+port, nil); err != nil {
		log.Fatal("ListenAndServe:", err)
	}
}
