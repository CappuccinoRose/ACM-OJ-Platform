// Package notify 负责 WebSocket 票据、连接与终态结果扇出。
package notify

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/redis/go-redis/v9"

	"github.com/acm-oj/oj-go/internal/constants"
)

var consumeTicketScript = redis.NewScript(`
local value = redis.call('GET', KEYS[1])
if value then
  redis.call('DEL', KEYS[1])
end
return value
`)

// TicketStore 保存一次性 WS 票据。
type TicketStore struct {
	cache *redis.Client
}

// NewTicketStore 构造票据存储；使用 Redis 缓存逻辑库。
func NewTicketStore(cache *redis.Client) *TicketStore { return &TicketStore{cache: cache} }

// Issue 生成 60 秒有效的一次性票据并绑定用户。
func (t *TicketStore) Issue(ctx context.Context, userID int64) (string, int64, error) {
	buffer := make([]byte, 24)
	if _, err := rand.Read(buffer); err != nil {
		return "", 0, err
	}
	ticket := hex.EncodeToString(buffer)
	err := t.cache.Set(ctx, "ws:ticket:"+ticket, strconv.FormatInt(userID, 10),
		constants.WSTicketTTLSeconds*time.Second).Err()
	return ticket, constants.WSTicketTTLSeconds, err
}

// Consume 读取并立即删除票据。
func (t *TicketStore) Consume(ctx context.Context, ticket string) (int64, error) {
	value, err := consumeTicketScript.Run(ctx, t.cache, []string{"ws:ticket:" + ticket}).Result()
	if err != nil {
		return 0, err
	}
	raw, ok := value.(string)
	if !ok || raw == "" {
		return 0, errors.New("ticket not found")
	}
	return strconv.ParseInt(raw, 10, 64)
}

// Client 是一条 WebSocket 连接。
type Client struct {
	conn      *websocket.Conn
	userID    int64
	writeMu   sync.Mutex
	closeOnce sync.Once
	done      chan struct{}
}

func (c *Client) write(payload []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	return c.conn.WriteMessage(websocket.TextMessage, payload)
}

func (c *Client) close() {
	c.closeOnce.Do(func() {
		close(c.done)
		_ = c.conn.Close()
	})
}

// Hub 维护本实例内连接与 publicId 订阅关系。
type Hub struct {
	mu      sync.RWMutex
	clients map[*Client]struct{}
	subs    map[string]map[*Client]struct{}
}

// NewHub 构造 Hub。
func NewHub() *Hub {
	return &Hub{
		clients: make(map[*Client]struct{}),
		subs:    make(map[string]map[*Client]struct{}),
	}
}

// Count 返回本实例连接数，供健康检查使用。
func (h *Hub) Count() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

func (h *Hub) register(client *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clients[client] = struct{}{}
}

func (h *Hub) unregister(client *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.clients, client)
	for publicID, clients := range h.subs {
		delete(clients, client)
		if len(clients) == 0 {
			delete(h.subs, publicID)
		}
	}
}

func (h *Hub) subscribe(client *Client, publicID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.subs[publicID]; !ok {
		h.subs[publicID] = make(map[*Client]struct{})
	}
	h.subs[publicID][client] = struct{}{}
}

// Deliver 只向订阅了该 publicId 的本机连接投递。
func (h *Hub) Deliver(publicID string, payload []byte) {
	h.mu.RLock()
	clients := make([]*Client, 0, len(h.subs[publicID]))
	for client := range h.subs[publicID] {
		clients = append(clients, client)
	}
	h.mu.RUnlock()
	for _, client := range clients {
		if err := client.write(payload); err != nil {
			client.close()
			h.unregister(client)
		}
	}
}

// Publisher 把终态结果发布到 Redis Pub/Sub，供所有实例扇出。
type Publisher struct {
	client *redis.Client
}

// NewPublisher 构造推送发布器；使用 Pub/Sub 逻辑库。
func NewPublisher(client *redis.Client) *Publisher { return &Publisher{client: client} }

// PublishResult 发布终态结果；只含契约允许字段。
func (p *Publisher) PublishResult(ctx context.Context, publicID, status string, judgeTimeMs, judgeMemoryKB int64) error {
	payload, err := json.Marshal(map[string]any{
		"type":          "result",
		"publicId":      publicID,
		"status":        status,
		"judgeTimeMs":   judgeTimeMs,
		"judgeMemoryKb": judgeMemoryKB,
	})
	if err != nil {
		return err
	}
	return p.client.Publish(ctx, constants.WSChannel(publicID), payload).Err()
}

// RunSubscriber 订阅 ws:submission:* 并分发到本机 Hub；断线自动重连。
func RunSubscriber(ctx context.Context, client *redis.Client, hub *Hub) {
	pubsub := client.PSubscribe(ctx, "ws:submission:*")
	defer pubsub.Close()
	channel := pubsub.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case message, ok := <-channel:
			if !ok {
				return
			}
			publicID := trimChannel(message.Channel)
			if publicID == "" {
				continue
			}
			hub.Deliver(publicID, []byte(message.Payload))
		}
	}
}

func trimChannel(channel string) string {
	const prefix = "ws:submission:"
	if len(channel) <= len(prefix) {
		return ""
	}
	return channel[len(prefix):]
}
