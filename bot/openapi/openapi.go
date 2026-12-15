package openapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/sirupsen/logrus"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

type Openapi struct {
	appID        uint64
	clientSecret string
	sandbox      bool // 兼容旧配置；平台已统一为 api.bot.qq.com，不再区分沙箱域名

	httpClient *http.Client
	timeout    time.Duration

	mu            sync.RWMutex
	accessToken   string
	tokenExpireAt time.Time

	refreshMu sync.Mutex

	ticker    *time.Ticker
	stopCh    chan struct{}
	closeOnce sync.Once
}

func New(appID uint64, appSecret string, sandbox bool) (*Openapi, error) {
	openapi := &Openapi{
		appID:        appID,
		clientSecret: appSecret,
		sandbox:      sandbox,
		httpClient:   &http.Client{},
		timeout:      10 * time.Second,
		ticker:       time.NewTicker(30 * time.Second),
		stopCh:       make(chan struct{}),
	}

	ctx, cancel := context.WithTimeout(context.Background(), openapi.timeout)
	defer cancel()
	err := openapi.ensureAccessToken(ctx)
	if err != nil {
		openapi.ticker.Stop()
		return nil, err
	}

	go func() {
		for {
			select {
			case <-openapi.stopCh:
				openapi.ticker.Stop()
				return
			case <-openapi.ticker.C:
				ctx, cancel := context.WithTimeout(context.Background(), openapi.timeout)
				err := openapi.ensureAccessToken(ctx)
				cancel()
				if err != nil {
					logrus.Errorf("refresh access token fail. %v", err)
				}
			}
		}
	}()

	return openapi, nil
}

func (o *Openapi) Close() {
	o.closeOnce.Do(func() {
		close(o.stopCh)
	})
}

func (o *Openapi) request(ctx context.Context, request Request, response Response, pathParams map[string]string) (err error) {
	reqCtx, cancel := context.WithTimeout(ctx, o.timeout)
	defer cancel()

	accessToken, err := o.AccessToken(reqCtx)
	if err != nil {
		return err
	}
	byteBody, err := request.Marshal()
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(reqCtx, request.Method(), o.getURL(request.URI(), pathParams), bytes.NewReader(byteBody))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Authorization", fmt.Sprintf("QQBot %s", accessToken))
	req.Header.Set("X-Union-Appid", fmt.Sprintf("%d", o.appID))
	startAt := time.Now()
	resp, err := o.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	byteRespBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	logrus.Infof("openapi request. url: %s, t: %s, req_body: %s, resp_body: %s", req.URL, time.Now().Sub(startAt).String(), string(byteBody), string(byteRespBody))

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return parseErrorResponse(resp.StatusCode, byteRespBody)
	}
	trimmedBody := bytes.TrimSpace(byteRespBody)
	if len(trimmedBody) == 0 {
		return nil
	}
	// 部分业务失败 HTTP 状态码仍为 200，需要再检查 err_code/code
	var errResp ErrorResponse
	if err = json.Unmarshal(trimmedBody, &errResp); err == nil && errResp.ErrorCode() != 0 {
		return errResp.Error()
	}
	if response == nil {
		return nil
	}
	return response.Unmarshal(byteRespBody)
}

func parseErrorResponse(statusCode int, body []byte) error {
	var errResp ErrorResponse
	if err := json.Unmarshal(bytes.TrimSpace(body), &errResp); err == nil && errResp.ErrorCode() != 0 {
		return errResp.Error()
	}
	return fmt.Errorf("http status %d: %s", statusCode, strings.TrimSpace(string(body)))
}

// AccessToken 获取当前可用的 access token，临近过期时会自动刷新
func (o *Openapi) AccessToken(ctx context.Context) (string, error) {
	if err := o.ensureAccessToken(ctx); err != nil {
		// 刷新失败时，如果旧 token 尚未过期，仍继续使用旧 token
		o.mu.RLock()
		token := o.accessToken
		expireAt := o.tokenExpireAt
		o.mu.RUnlock()
		if token != "" && time.Now().Before(expireAt) {
			logrus.Warnf("refresh access token fail, use current token. err: %v", err)
			return token, nil
		}
		return "", err
	}
	o.mu.RLock()
	defer o.mu.RUnlock()
	return o.accessToken, nil
}

const accessTokenRefreshWindow = 60 * time.Second

func (o *Openapi) ensureAccessToken(ctx context.Context) error {
	o.mu.RLock()
	token := o.accessToken
	expireAt := o.tokenExpireAt
	o.mu.RUnlock()
	if token != "" && time.Until(expireAt) > accessTokenRefreshWindow {
		return nil
	}

	o.refreshMu.Lock()
	defer o.refreshMu.Unlock()

	// 双重检查，避免并发重复刷新
	o.mu.RLock()
	token = o.accessToken
	expireAt = o.tokenExpireAt
	o.mu.RUnlock()
	if token != "" && time.Until(expireAt) > accessTokenRefreshWindow {
		return nil
	}
	return o.refreshAccessToken(ctx)
}

// refreshAccessToken 刷新 access token，调用方需持有 refreshMu
func (o *Openapi) refreshAccessToken(ctx context.Context) (err error) {
	var reqBody = struct {
		AppId        string `json:"appId"`
		ClientSecret string `json:"clientSecret"`
	}{
		AppId:        fmt.Sprintf("%d", o.appID),
		ClientSecret: o.clientSecret,
	}
	byteReqBody, err := json.Marshal(reqBody)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.getAccessTokenURL(), bytes.NewReader(byteReqBody))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	resp, err := o.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	var respBody struct {
		Code        int64       `json:"code"`
		ErrCode     int64       `json:"err_code"`
		Message     string      `json:"message"`
		TraceID     string      `json:"trace_id"`
		AccessToken string      `json:"access_token"`
		ExpiresIn   json.Number `json:"expires_in"`
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if err = decoder.Decode(&respBody); err != nil {
		return fmt.Errorf("decode access token response fail: %v, body: %s", err, string(body))
	}
	code := respBody.ErrCode
	if code == 0 {
		code = respBody.Code
	}
	if code != 0 {
		if respBody.TraceID != "" {
			return fmt.Errorf("%d %s (trace_id: %s)", code, respBody.Message, respBody.TraceID)
		}
		return fmt.Errorf("%d %s", code, respBody.Message)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("get access token fail. http status %d: %s", resp.StatusCode, string(body))
	}
	if respBody.AccessToken == "" {
		return fmt.Errorf("get access token fail. empty access_token")
	}
	expiresIn, parseErr := respBody.ExpiresIn.Int64()
	if parseErr != nil || expiresIn <= 0 {
		expiresIn = 7200
	}

	o.mu.Lock()
	o.accessToken = respBody.AccessToken
	o.tokenExpireAt = time.Now().Add(time.Duration(expiresIn) * time.Second)
	o.mu.Unlock()

	return nil
}
