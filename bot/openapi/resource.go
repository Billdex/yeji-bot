package openapi

import (
	"fmt"
	"net/url"
	"strings"
)

const accessTokenURI = "/app/getAppAccessToken"

const (
	scheme = "https"

	// 平台已统一接口域名为 api.bot.qq.com，不再区分沙箱域名
	domain = "api.bot.qq.com"
)

const (
	gatewayURI    = "/gateway"     // 获取 ws 接入地址
	gatewayBotURI = "/gateway/bot" // 获取 ws 接入地址与分片信息

	uploadGroupFileURI = "/v2/groups/{group_openid}/files" // 上传群聊用的富媒体文件

	postGroupMessageURI = "/v2/groups/{group_openid}/messages" // 发送群聊消息
)

func (o *Openapi) getAccessTokenURL() string {
	return fmt.Sprintf("%s://%s%s", scheme, domain, accessTokenURI)
}

func (o *Openapi) getURL(endpoint string, pathParams map[string]string) string {
	if len(pathParams) > 0 {
		for p, v := range pathParams {
			endpoint = strings.Replace(endpoint, "{"+p+"}", url.PathEscape(v), -1)
		}
	}
	return fmt.Sprintf("%s://%s%s", scheme, domain, endpoint)
}
