package qbot

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/gorilla/websocket"
	"github.com/pkg/errors"
	"github.com/sirupsen/logrus"
	"github.com/tidwall/gjson"
	"net/http"
	"reflect"
	"runtime"
	"sync"
	"time"
	"yeji-bot/bot/openapi"
)

type Client struct {
	conn       *websocket.Conn
	httpClient *http.Client
	session    *Session
	api        *openapi.Openapi

	sessionMu sync.Mutex
	writeMu   sync.Mutex

	eventHandlers *EventHandlers

	closeErrChan    chan error
	heartBeatTicker *time.Ticker
}

// New 创建客户端。token 鉴权方式已废弃，统一使用 AppSecret 换取 AccessToken。
func New(appID uint64, appSecret string, intent Intent, sandbox bool) (*Client, error) {
	api, err := openapi.New(appID, appSecret, sandbox)
	if err != nil {
		return nil, errors.Wrap(err, "new openapi fail")
	}
	session := &Session{
		Intent: intent,
	}
	c := &Client{
		httpClient:      &http.Client{},
		session:         session,
		api:             api,
		eventHandlers:   &EventHandlers{},
		heartBeatTicker: time.NewTicker(10 * time.Second),
	}
	// 心跳定时器在收到 Hello 后启动
	c.heartBeatTicker.Stop()
	return c, nil
}

func (c *Client) Close() {
	if c.conn != nil {
		_ = c.conn.Close()
	}
	c.heartBeatTicker.Stop()
	c.api.Close()
}

func (c *Client) Start() (err error) {
	reconnectCnt := 0
	for reconnectCnt < 5 {
		time.Sleep(5 * time.Second) // 5秒内最多尝试连接一次
		reconnectCnt++
		err = c.connect()
		if err != nil {
			logrus.Errorf("try connect fail. err: %v", err)
			continue
		}
		reconnectCnt = 0
		err = c.listening()
		if err != nil {
			logrus.Errorf("keep listening fail. err: %v", err)
			continue
		}
	}
	return errors.New("try reconnect fail too much count")
}

func (c *Client) connect() (err error) {
	// 每次连接重新获取网关地址
	apResp, apErr := c.api.WS(context.Background())
	if apErr != nil {
		return errors.Wrap(apErr, "get ws ap fail")
	}
	if apResp.URL == "" {
		return errors.New("invalid ws ap url")
	}
	c.sessionMu.Lock()
	c.session.URL = apResp.URL
	c.sessionMu.Unlock()

	c.heartBeatTicker.Stop()
	c.closeErrChan = make(chan error, 10)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c.conn, _, err = websocket.DefaultDialer.DialContext(ctx, apResp.URL, nil)
	if err != nil {
		return errors.Wrap(err, "dial err")
	}
	logrus.Infof("websocket dial success. url: %s, intent: %d", apResp.URL, c.session.Intent)
	return nil
}

func (c *Client) listening() error {
	errCh := c.closeErrChan
	conn := c.conn
	go c.recvMessage(conn, errCh)
	defer func() {
		c.heartBeatTicker.Stop()
		if conn != nil {
			if err := conn.Close(); err != nil {
				logrus.Errorf("close websocket fail. err: %v", err)
			}
		}
	}()

	for {
		select {
		case <-c.heartBeatTicker.C:
			var data interface{}
			c.sessionMu.Lock()
			if c.session.LastSeq > 0 {
				seq := c.session.LastSeq
				data = &seq
			}
			session := *c.session
			c.sessionMu.Unlock()
			logrus.Infof("heart beat. session: %+v", session)
			err := c.Write(&WSPayload{
				WSPayloadBase: WSPayloadBase{
					OPCode: OPCodeHeartbeat,
				},
				Data: data, // 首次连接无 seq 时序列化为 null
			})
			if err != nil {
				logrus.Errorf("send heart beat fail. err: %v", err)
				return errors.New("send heart beat fail")
			}
		case err := <-errCh:
			logrus.Errorf("close err chan. err: %v", err)
			return err
		}
	}
}

// ParseData 解析数据
func ParseData(message []byte, target interface{}) error {
	data := gjson.Get(string(message), "d")
	return json.Unmarshal([]byte(data.String()), target)
}

func (c *Client) snapshotSession() Session {
	c.sessionMu.Lock()
	defer c.sessionMu.Unlock()
	return *c.session
}

func (c *Client) recvMessage(conn *websocket.Conn, errCh chan error) {
	defer func() {
		if e := recover(); e != nil {
			buf := make([]byte, 2048)
			buf = buf[:runtime.Stack(buf, false)]
			session := c.snapshotSession()
			logrus.Errorf("[recvMessage] panic. session: %+v. err: %v, stack: %s", session, e, buf)
			select {
			case errCh <- fmt.Errorf("recvMessage panic: %v", e):
			default:
			}
			return
		}
	}()
	for {
		_, message, err := conn.ReadMessage()
		if err != nil {
			select {
			case errCh <- errors.Wrap(err, "read message fail"):
			default:
			}
			return
		}
		payload := &WSPayload{}
		err = json.Unmarshal(message, payload)
		if err != nil {
			logrus.Errorf("json unmarshal payload fail. err: %v, raw message: %s", err, string(message))
			continue
		}
		payload.RawMessage = message
		if payload.Seq > 0 {
			c.sessionMu.Lock()
			c.session.LastSeq = payload.Seq
			c.sessionMu.Unlock()
		}
		logrus.Infof("recv data. op: %d %s. raw message: %s", payload.OPCode, OPMeans(payload.OPCode), string(message))

		err = c.parseAndHandle(payload)
		if err != nil {
			logrus.Errorf("parseAndHandle fail. err: %v", err)
		}
	}
}

func (c *Client) Write(message *WSPayload) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if c.conn == nil {
		return errors.New("websocket not connected")
	}
	b, err := json.Marshal(message)
	if err != nil {
		return errors.Wrapf(err, "json marshal message fail. message: %+v", *message)
	}
	err = c.conn.WriteMessage(websocket.TextMessage, b)
	if err != nil {
		return err
	}
	return nil
}

// accessToken 返回 WebSocket 鉴权使用的 QQBot {AccessToken}
func (c *Client) wsToken() (string, error) {
	token, err := c.api.AccessToken(context.Background())
	if err != nil {
		return "", err
	}
	return "QQBot " + token, nil
}

// Identify 进行鉴权
func (c *Client) Identify() error {
	token, err := c.wsToken()
	if err != nil {
		return errors.Wrap(err, "get access token fail")
	}
	payload := &WSPayload{
		WSPayloadBase: WSPayloadBase{
			OPCode: OPCodeIdentity,
		},
		Data: WSIdentityData{
			Token:   token,
			Intents: c.session.Intent,
			Shard:   []uint32{0, 1}, // 不分片
			Properties: IdentityProperties{
				Os:      runtime.GOOS,
				Browser: "qbot",
				Device:  "qbot",
			},
		},
	}
	return c.Write(payload)
}

func (c *Client) Resume() error {
	token, err := c.wsToken()
	if err != nil {
		return errors.Wrap(err, "get access token fail")
	}
	c.sessionMu.Lock()
	sessionID := c.session.ID
	lastSeq := c.session.LastSeq
	c.sessionMu.Unlock()
	payload := &WSPayload{
		WSPayloadBase: WSPayloadBase{
			OPCode: OPCodeResume,
		},
		Data: WSResumeData{
			Token:     token,
			SessionID: sessionID,
			Seq:       lastSeq,
		},
	}
	return c.Write(payload)
}

func (c *Client) RegisterHandlerScheduler(schedulers ...interface{}) {
	for _, s := range schedulers {
		switch s.(type) {
		case IDefaultHandlerScheduler:
			c.eventHandlers.DefaultHandler = s.(IDefaultHandlerScheduler).Handler()
			logrus.Info("register DefaultHandlerScheduler success")
		case IReadyHandlerScheduler:
			c.eventHandlers.ReadyHandler = s.(IReadyHandlerScheduler).Handler()
			logrus.Info("register ReadyHandlerScheduler success")
		case IGroupAtMessageHandlerScheduler:
			logrus.Info("register GroupAtMessageHandlerScheduler success")
			c.eventHandlers.GroupAtMessageHandler = s.(IGroupAtMessageHandlerScheduler).Handler()
		default:
			logrus.Warnf("register unknown handler schcheduler :%s", reflect.TypeOf(s).Name())
		}
	}
}

type eventParseFunc func(*Client, *WSPayload) error

var eventParseFuncMap = map[OPCode]map[EventType]eventParseFunc{
	OPCodeHello: {
		EventTypeNone: (*Client).helloHandler,
	},
	OPCodeReconnect: {
		EventTypeNone: (*Client).reconnectHandler,
	},
	OPCodeInvalidSession: {
		EventTypeNone: (*Client).invalidSessionHandler,
	},
	OPCodeHeartbeatAck: {
		EventTypeNone: (*Client).heartbeatAckHandler,
	},
	OPCodeDispatchEvent: {
		EventReady:                (*Client).readyHandler,
		EventResumed:              (*Client).resumedHandler,
		EventGroupAtMessageCreate: (*Client).groupAtMessageHandler,
	},
}

func (c *Client) parseAndHandle(payload *WSPayload) error {
	handler, has := eventParseFuncMap[payload.OPCode][payload.Type]
	if has {
		return handler(c, payload)
	}
	if c.eventHandlers.DefaultHandler != nil {
		return c.eventHandlers.DefaultHandler(c.api, payload)
	}
	return nil
}

func (c *Client) helloHandler(payload *WSPayload) error {
	helloData := &WSHelloData{}
	err := ParseData(payload.RawMessage, helloData)
	if err != nil {
		return errors.Wrap(err, "parse hello data fail")
	}
	// 根据情况决定是重新鉴权还是发起重连
	sessionID := c.snapshotSession().ID
	if sessionID != "" {
		err = c.Resume()
		if err != nil {
			return errors.Wrap(err, "send resume fail")
		}
	} else {
		err = c.Identify()
		if err != nil {
			return errors.Wrap(err, "send identify fail")
		}
	}
	interval := helloData.HeartbeatInterval
	if interval <= 0 {
		interval = 45000
	}
	c.heartBeatTicker.Reset(time.Duration(interval) * time.Millisecond)
	return nil
}

func (c *Client) reconnectHandler(payload *WSPayload) error {
	// 连接时间太长会收到这个，需要重新连接
	// 直接 close，交给上层执行重连
	c.sendCloseErr(errors.New("need reconnect"))
	return nil
}

func (c *Client) invalidSessionHandler(payload *WSPayload) error {
	c.sessionMu.Lock()
	c.session.ID = ""
	c.session.LastSeq = 0
	c.sessionMu.Unlock()
	c.sendCloseErr(errors.New("invalid session"))
	return nil
}

func (c *Client) sendCloseErr(err error) {
	if c.closeErrChan == nil {
		return
	}
	select {
	case c.closeErrChan <- err:
	default:
	}
}

func (c *Client) heartbeatAckHandler(payload *WSPayload) error {
	logrus.Infof("heartbeat ack. message: %s", payload.RawMessage)
	return nil
}

func (c *Client) resumedHandler(payload *WSPayload) error {
	logrus.Infof("session resumed. session: %+v", c.snapshotSession())
	return nil
}

func (c *Client) readyHandler(payload *WSPayload) error {
	readyData := &WSReadyData{}
	err := ParseData(payload.RawMessage, readyData)
	if err != nil {
		return errors.Wrap(err, "parse ready data fail")
	}
	c.sessionMu.Lock()
	c.session.ID = readyData.SessionID
	c.session.User.ID = readyData.User.ID
	c.session.User.Username = readyData.User.Username
	c.sessionMu.Unlock()

	if c.eventHandlers.ReadyHandler != nil {
		return c.eventHandlers.ReadyHandler(c.api, payload, readyData)
	}
	return nil
}

func (c *Client) groupAtMessageHandler(payload *WSPayload) error {
	groupAtMessageData := &WSGroupAtMessageData{}
	err := ParseData(payload.RawMessage, groupAtMessageData)
	if err != nil {
		return errors.Wrap(err, "parse group at message data fail")
	}
	groupAtMessageData.WSPayloadBase = payload.WSPayloadBase
	if c.eventHandlers.GroupAtMessageHandler != nil {
		return c.eventHandlers.GroupAtMessageHandler(c.api, payload, groupAtMessageData)
	}
	return nil
}
