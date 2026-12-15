package openapi

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

// 发送消息协议
// https://bot.q.qq.com/wiki/develop/api-v2/server-inter/message/send-receive/send.html

type MsgType int

const (
	MsgTypeText     MsgType = 0 // 文本消息
	MsgTypeMarkdown MsgType = 2 // markdown 格式消息
	MsgTypeArk      MsgType = 3 // ark 消息
	MsgTypeEmbed    MsgType = 4 // embed 消息
	MsgTypeMedia    MsgType = 7 // 富媒体消息, 包含图片、视频
	MsgTypeCard     MsgType = 8 // 图文卡片消息
)

type PostGroupMessageReq struct {
	Content          string            `json:"content,omitempty"`           // 消息文本内容，msg_type=0 时为全文；传了 markdown 时必须为空
	MsgType          MsgType           `json:"msg_type"`                    // 消息类型
	Markdown         *Markdown         `json:"markdown,omitempty"`          // markdown 格式消息，MsgType 为 MsgTypeMarkdown(2) 时必填
	Keyboard         *Keyboard         `json:"keyboard,omitempty"`          // 消息按钮，放在文字内容底部
	Media            *Media            `json:"media,omitempty"`             // 富媒体消息，MsgType 为 MsgTypeMedia(7) 时可用
	Card             *MessageCard      `json:"card,omitempty"`              // 图文卡片消息，MsgType 为 MsgTypeCard(8) 时必填
	MsgId            string            `json:"msg_id,omitempty"`            // 前置收到的用户发送过来的消息 ID，用于发送被动消息（回复）
	MsgSeq           int64             `json:"msg_seq,omitempty"`           // 回复消息的序号，与 msg_id 联合使用，避免相同消息id回复重复发送，不填默认是 1
	EventId          string            `json:"event_id,omitempty"`          // 被动回复的事件 ID，与 msg_id 二选一
	MessageReference *MessageReference `json:"message_reference,omitempty"` // 引用回复
}

type Markdown struct {
	Content                  string `json:"content,omitempty"`                     // markdown 内容
	ForceVerifyImageResource bool   `json:"force_verify_image_resource,omitempty"` // 是否校验图片转存结果
}

// Keyboard 消息按钮 https://bot.q.qq.com/wiki/develop/api-v2/server-inter/message/trans/msg-btn.html
type Keyboard struct {
	Id      string           `json:"id,omitempty"`      // 内嵌键盘模板 ID
	Content *KeyboardContent `json:"content,omitempty"` // 自定义键盘布局，与 id 互斥
}

type KeyboardContent struct {
	Rows []KeyboardButtonsRow `json:"rows,omitempty"`
}

type KeyboardButtonsRow struct {
	Buttons []KeyboardButton `json:"buttons,omitempty"`
}

type KeyboardButton struct {
	Id         string                   `json:"id,omitempty"`
	RenderData KeyboardButtonRenderData `json:"render_data"`
	Action     KeyboardButtonAction     `json:"action"`
	GroupId    string                   `json:"group_id,omitempty"` // 分组ID，只有 action.type=1 时有效
}

type KeyboardButtonRenderDataStyle int

const (
	KeyboardButtonRenderDataStyleGray      KeyboardButtonRenderDataStyle = 0 // 按钮样式 灰色线框
	KeyboardButtonRenderDataStyleBlue      KeyboardButtonRenderDataStyle = 1 // 按钮样式 蓝色线框
	KeyboardButtonRenderDataStyleWhiteRed  KeyboardButtonRenderDataStyle = 3 // 白色背景+红色字体
	KeyboardButtonRenderDataStyleBlueWhite KeyboardButtonRenderDataStyle = 4 // 蓝色背景+白色字体
)

type KeyboardButtonRenderData struct {
	Label        string                        `json:"label,omitempty"`         // 按钮文案
	VisitedLabel string                        `json:"visited_label,omitempty"` // 点击后的按钮文案
	Style        KeyboardButtonRenderDataStyle `json:"style"`                   // 按钮样式
	Action       KeyboardButtonAction          `json:"action"`                  // 按钮响应动作
}

type KeyboardButtonActionType int

const (
	KeyboardButtonActionTypeLink        = 0 // 跳转按钮：http 或 小程序 客户端识别 scheme
	KeyboardButtonActionTypeCallback    = 1 // 回调按钮：回调后台接口, data 传给后台
	KeyboardButtonActionTypeInstruction = 2 // 指令按钮：自动在输入框插入 @bot data
)

type KeyboardButtonActionAnchor int

const (
	KeyboardButtonActionAnchorQImage = 1 // 唤起手 Q 选图器
)

type KeyboardButtonAction struct {
	Type          KeyboardButtonActionType       `json:"type"`                     // 按钮类型
	Permission    KeyboardButtonActionPermission `json:"permission"`               // 按钮权限
	Data          string                         `json:"data,omitempty"`           // 操作相关的数据
	ClickLimit    int                            `json:"click_limit,omitempty"`    // 已废弃，可点击次数限制，0=无限
	Reply         bool                           `json:"reply,omitempty"`          // 指令按钮可用 指令是否带引用回复本消息
	Enter         bool                           `json:"enter,omitempty"`          // 指令按钮可用 点击按钮后直接自动发送 data
	Anchor        KeyboardButtonActionAnchor     `json:"anchor,omitempty"`         // 指令按钮可用 设置后后会忽略 action.enter 配置
	UnSupportTips string                         `json:"unsupport_tips,omitempty"` // 客户端不支持本 action 时候弹出的 toast文案
	Modal         *Modal                         `json:"modal,omitempty"`          // 用户点击二次确认操作
}

type Modal struct {
	Content     string `json:"content,omitempty"`      // 二次确认的提示文本，最多40个字符，不能有URL
	ConfirmText string `json:"confirm_text,omitempty"` // 二次确认提示确认按钮中的文字，最多4个字符
	CancelText  string `json:"cancel_text,omitempty"`  // 二次确认提示取消按钮中的文字，最多4个字符
}

type KeyboardButtonActionPermissionType int

const (
	KeyboardButtonActionPermissionTypeSpecialUser = 0 // 指定用户可操作
	KeyboardButtonActionPermissionTypeAdmin       = 1 // 仅管理者可操作
	KeyboardButtonActionPermissionTypeAllUser     = 2 // 所有人可操作
)

type KeyboardButtonActionPermission struct {
	Type           KeyboardButtonActionPermissionType `json:"type"`                       // 权限类型
	SpecifyUserIds []string                           `json:"specify_user_ids,omitempty"` // 有权限的用户 id 列表
	SpecifyRoleIds []string                           `json:"specify_role_ids,omitempty"` // 有权限的身份组 id 列表（仅频道可用）
}

type Media struct {
	FileInfo string `json:"file_info,omitempty"`
}

type MessageReference struct {
	MessageId string `json:"message_id,omitempty"` // 被引用消息 ID
}

type MessageCard struct {
	Type    string              `json:"type,omitempty"`    // 卡片类型：tuwen 图文卡片
	Content *MessageCardContent `json:"content,omitempty"` // 卡片消息内容
}

type MessageCardContent struct {
	Title       string `json:"title,omitempty"`       // 1-50 字符
	Description string `json:"description,omitempty"` // 1-200 字符
	URL         string `json:"url,omitempty"`         // 必须为 https，长度 <= 1024
	PicURL      string `json:"pic_url,omitempty"`     // 必须为 https，长度 <= 1024
}

func (p *PostGroupMessageReq) Method() string {
	return http.MethodPost
}

func (p *PostGroupMessageReq) URI() string {
	return postGroupMessageURI
}

func (p *PostGroupMessageReq) Marshal() ([]byte, error) {
	return json.Marshal(*p)
}

type PostGroupMessageResp struct {
	Id        string    `json:"id"`        // 消息唯一 ID
	Timestamp time.Time `json:"timestamp"` // 发送时间
}

func (p *PostGroupMessageResp) Unmarshal(bytes []byte) error {
	return json.Unmarshal(bytes, p)
}

func (o *Openapi) PostGroupMessage(ctx context.Context, groupOpenid string, req *PostGroupMessageReq) (*PostGroupMessageResp, error) {
	resp := new(PostGroupMessageResp)
	switch req.MsgType {
	case MsgTypeText:
		if req.Content != "" && req.MsgId != "" {
			// 回复消息会带 at, 为保证文本格式首行换行
			req.Content = "\n" + req.Content
		}
	case MsgTypeMarkdown:
		// 传了 markdown 后 content 必须为空
		req.Content = ""
	}
	err := o.request(ctx, req, resp, map[string]string{
		"group_openid": groupOpenid,
	})
	return resp, err
}
