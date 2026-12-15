package qbot

import "time"

// EventType 事件类型
type EventType string

// WSPayload websocket 消息结构
type WSPayload struct {
	WSPayloadBase
	Data       interface{} `json:"d,omitempty"`
	RawMessage []byte      `json:"-"` // 原始的 message 数据
}

// WSPayloadBase 基础消息结构，排除了 data
type WSPayloadBase struct {
	OPCode OPCode    `json:"op"`
	Seq    int64     `json:"s,omitempty"`
	Type   EventType `json:"t,omitempty"`
}

// 以下为发送到 websocket 的 data

// WSIdentityData 鉴权数据
type WSIdentityData struct {
	Token      string             `json:"token"`
	Intents    Intent             `json:"intents"`
	Shard      []uint32           `json:"shard"` // array of two integers (shard_id, num_shards)
	Properties IdentityProperties `json:"properties,omitempty"`
}

type IdentityProperties struct {
	Os      string `json:"$os,omitempty"`
	Browser string `json:"$browser,omitempty"`
	Device  string `json:"$device,omitempty"`
}

// WSResumeData 重连数据
type WSResumeData struct {
	Token     string `json:"token"`
	SessionID string `json:"session_id"`
	Seq       int64  `json:"seq"`
}

// 以下为会收到的事件data

// WSHelloData hello 返回
type WSHelloData struct {
	HeartbeatInterval int `json:"heartbeat_interval"`
}

// WSReadyData ready，鉴权后返回
type WSReadyData struct {
	Version   int    `json:"version"`
	SessionID string `json:"session_id"`
	User      struct {
		ID       string `json:"id"`
		Username string `json:"username"`
		Bot      bool   `json:"bot"`
	} `json:"user"`
	Shard []uint32 `json:"shard"`
}

// WSGroupAtMessageData 群@机器人消息事件
// 参考 GROUP_AT_MESSAGE_CREATE 事件结构
type WSGroupAtMessageData struct {
	WSPayloadBase
	Id               string              `json:"id"`
	Author           GroupUser           `json:"author"`
	Content          string              `json:"content"`
	GroupId          string              `json:"group_id"`
	GroupOpenid      string              `json:"group_openid"`
	Timestamp        time.Time           `json:"timestamp"`
	MessageType      int                 `json:"message_type"`                 // 消息内容类型
	MessageScene     *MessageScene       `json:"message_scene,omitempty"`      // 消息场景上下文
	Attachments      []MessageAttachment `json:"attachments,omitempty"`        // 消息附件
	Mentions         []GroupMentionsUser `json:"mentions,omitempty"`           // 消息中@的用户列表（不含@机器人自身）
	ArkData          *ARKData            `json:"ark_data,omitempty"`           // 结构化卡片消息数据
	MsgElements      []MsgElement        `json:"msg_elements,omitempty"`       // 消息元素列表
	UnionGroupOpenid string              `json:"union_group_openid,omitempty"` // 跨应用关联群openid

	CmdName string `json:"-"` // 指令名称
}

type GroupUser struct {
	Id             string `json:"id"`              // 用户唯一标识（OpenID 格式）
	Username       string `json:"username"`        // 用户昵称
	Avatar         string `json:"avatar"`          // 用户头像 URL
	Bot            bool   `json:"bot"`             // 是否为机器人
	UnionOpenid    string `json:"union_openid"`    // 跨应用关联用户openid
	MemberOpenid   string `json:"member_openid"`   // 群成员 OpenID
	MemberRole     string `json:"member_role"`     // 群内角色：member=普通成员, admin=管理员, owner=群主
	MemberNickname string `json:"member_nickname"` // 群场景：用户在群内的昵称
}

type MessageScene struct {
	Source string   `json:"source"` // 场景来源。default=默认聊天窗口
	Ext    []string `json:"ext"`    // 扩展数据列表，key=value 格式：msg_idx/ref_msg_idx/auth_token
}

type MessageAttachment struct {
	Url          string `json:"url"`            // 附件下载 URL
	Filename     string `json:"filename"`       // 文件名
	Width        int    `json:"width"`          // 图片宽度（像素）
	Height       int    `json:"height"`         // 图片高度（像素）
	Size         int    `json:"size"`           // 文件大小（字节）
	ContentType  string `json:"content_type"`   // 附件内容类型（MIME 类型）
	VoiceWavUrl  string `json:"voice_wav_url"`  // 语音消息 SILK 等转换后的 WAV 文件 URL
	AsrReferText string `json:"asr_refer_text"` // 语音消息 ASR 参考结果
}

type GroupMentionsUser struct {
	Id             string `json:"id"`              // 用户唯一标识（OpenID 格式）
	Username       string `json:"username"`        // 用户昵称
	Bot            bool   `json:"bot"`             // 是否为机器人
	MemberOpenid   string `json:"member_openid"`   // 群成员 OpenID（群聊场景使用）
	MemberRole     string `json:"member_role"`     // 群内角色：member/admin/owner
	IsYou          bool   `json:"is_you"`          // 是否是@的当前bot
	Scope          string `json:"scope"`           // all：@全体成员，single：指定@对象
	MemberNickname string `json:"member_nickname"` // 用户在群内的昵称
}

type ARKData struct {
	Prompt  string                 `json:"prompt"`   // 卡片消息中的用户操作提示文本
	ArkType string                 `json:"ark_type"` // 卡片消息类型标识
	ArkName string                 `json:"ark_name"` // 卡片消息类型的中文名称
	Fields  map[string]interface{} `json:"fields"`   // 卡片消息字段
}

type MsgElement struct {
	MsgIdx      string              `json:"msg_idx"`                // 消息元素在列表中的引用消息索引
	MessageType int                 `json:"message_type"`           // 消息内容类型：0=普通文本, 3=结构化卡片, 101=并行消息, 102=聊天记录, 103=引用消息
	Content     string              `json:"content"`                // 消息正文内容
	Attachments []MessageAttachment `json:"attachments,omitempty"`  // 该元素携带的附件
	ArkData     *ARKData            `json:"ark_data,omitempty"`     // 结构化卡片消息数据
	MsgElements []MsgElement        `json:"msg_elements,omitempty"` // 嵌套消息元素列表（递归结构）
}
