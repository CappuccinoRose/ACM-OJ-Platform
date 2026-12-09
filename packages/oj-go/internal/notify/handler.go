package notify

import (
	"encoding/json"
	"log"
	"net/http"
	"regexp"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"

	"github.com/acm-oj/oj-go/internal/auth"
	"github.com/acm-oj/oj-go/internal/constants"
	"github.com/acm-oj/oj-go/internal/dto"
	"github.com/acm-oj/oj-go/internal/httpx"
	"github.com/acm-oj/oj-go/internal/repository"
)

var publicIDPattern = regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{26}$`)

// Handler 提供票据与 WebSocket 连接。
type Handler struct {
	tickets  *TicketStore
	hub      *Hub
	store    *repository.Store
	upgrader websocket.Upgrader
}

// NewHandler 构造 notify 模块。
func NewHandler(tickets *TicketStore, hub *Hub, store *repository.Store) *Handler {
	return &Handler{
		tickets: tickets,
		hub:     hub,
		store:   store,
		upgrader: websocket.Upgrader{
			ReadBufferSize:  4096,
			WriteBufferSize: 4096,
			CheckOrigin:     func(*http.Request) bool { return true },
		},
	}
}

// Ticket 处理 POST /ws/ticket。
func (h *Handler) Ticket(c *gin.Context) {
	user, ok := auth.CurrentUser(c)
	if !ok {
		httpx.Failed(c, constants.CodeUnauthenticated)
		return
	}
	ticket, expiresIn, err := h.tickets.Issue(c.Request.Context(), user.ID)
	if err != nil {
		httpx.Failed(c, constants.CodeInternal)
		return
	}
	httpx.OK(c, dto.Ticket{Ticket: ticket, ExpiresIn: expiresIn})
}

type subscribeRequest struct {
	Type      string   `json:"type"`
	PublicIDs []string `json:"publicIds"`
}

// Connect 处理 GET /ws?ticket=...
func (h *Handler) Connect(c *gin.Context) {
	ticket := c.Query("ticket")
	if ticket == "" {
		httpx.Failed(c, constants.CodeUnauthenticated)
		return
	}
	userID, err := h.tickets.Consume(c.Request.Context(), ticket)
	if err != nil {
		httpx.Failed(c, constants.CodeUnauthenticated)
		return
	}
	user, err := h.store.GetUserByID(c.Request.Context(), userID)
	if err != nil {
		httpx.Failed(c, constants.CodeUnauthenticated)
		return
	}
	if user.Status == constants.UserDisabled {
		httpx.Failed(c, constants.CodeAccountDisabled)
		return
	}
	conn, err := h.upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Printf("ws upgrade failed: user=%d err=%v", userID, err)
		return
	}
	client := &Client{conn: conn, userID: userID, done: make(chan struct{})}
	h.hub.register(client)
	defer func() {
		h.hub.unregister(client)
		client.close()
	}()

	go pingLoop(client)
	h.readLoop(c, client)
}

func pingLoop(client *Client) {
	ticker := time.NewTicker(constants.HeartbeatIntervalSec * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-client.done:
			return
		case <-ticker.C:
			payload := []byte(`{"type":"ping"}`)
			if err := client.write(payload); err != nil {
				client.close()
				return
			}
		}
	}
}

func (h *Handler) readLoop(c *gin.Context, client *Client) {
	client.conn.SetReadLimit(64 << 10)
	_ = client.conn.SetReadDeadline(time.Now().Add(90 * time.Second))
	client.conn.SetPongHandler(func(string) error {
		return client.conn.SetReadDeadline(time.Now().Add(90 * time.Second))
	})
	for {
		_, payload, err := client.conn.ReadMessage()
		if err != nil {
			return
		}
		_ = client.conn.SetReadDeadline(time.Now().Add(90 * time.Second))
		var request subscribeRequest
		if err := json.Unmarshal(payload, &request); err != nil {
			continue
		}
		if request.Type == "pong" {
			continue
		}
		if request.Type != "subscribe" {
			continue
		}
		if len(request.PublicIDs) > 100 {
			request.PublicIDs = request.PublicIDs[:100]
		}
		for _, publicID := range request.PublicIDs {
			if !publicIDPattern.MatchString(publicID) {
				continue
			}
			owned, err := h.store.OwnsSubmission(c.Request.Context(), client.userID, publicID)
			if err != nil {
				log.Printf("ws ownership check failed: user=%d public_id=%s err=%v", client.userID, publicID, err)
				continue
			}
			if owned {
				h.hub.subscribe(client, publicID)
			}
		}
	}
}
