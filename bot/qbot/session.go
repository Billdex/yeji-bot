package qbot

import "fmt"

type LoginUser struct {
	ID       string
	Username string
}

// Session 连接的 session 结构信息
type Session struct {
	ID      string
	URL     string
	Intent  Intent
	LastSeq int64
	User    LoginUser
}

func (s Session) String() string {
	return fmt.Sprintf("{ID:%s, URL:%s, Intent:%d, LastSeq:%d, User:{ID:%s, Username:%s}}", s.ID, s.URL, s.Intent, s.LastSeq, s.User.ID, s.User.Username)
}
