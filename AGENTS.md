# AGENTS.md

本文件为在此仓库中工作的 AI 编程助手提供项目约定与操作指南。

## 项目概述

yeji-bot 是《爆炒江湖》游戏的数据查询 QQ 群机器人（Go 1.20+），通过 QQ 机器人 WebSocket 接收群 @ 消息，调用 QQ OpenAPI 发送文本回复。游戏数据来自图鉴网/白菜菊花，导入 MySQL 后加载到进程内缓存供查询。

## 常用命令

```bash
# 编译（产物 /yeji-bot 已加入 .gitignore）
go build -o yeji-bot ./cmd/yeji-bot

# 编译全部包
go build ./...

# 静态检查
go vet ./...

# 运行（默认读取当前目录的 config.ini，也可显式指定）
./yeji-bot -c config/config.ini
```

- 配置文件模板见 `config/config.ini.example`，本地实际配置为 `config/config.ini`（已被 gitignore，禁止提交密钥）。
- 仓库目前没有单元测试；改动后至少确保 `go build ./...` 与 `go vet ./...` 通过。

## 目录结构与职责

| 目录 | 职责 |
| --- | --- |
| `cmd/yeji-bot` | 程序入口：加载配置、初始化 DB、注册消息处理器、启动 QQ 客户端 |
| `config` | INI 配置结构体与加载 |
| `bot/qbot` | QQ 机器人 WebSocket 客户端、事件分发、鉴权与会话 |
| `bot/openapi` | QQ OpenAPI HTTP 封装（AccessToken 自动刷新、发群消息等） |
| `bot/scheduler` | 指令路由、中间件链、消息去重、panic 捕获 |
| `middleware` | `MustAdmin`（管理员校验）、`Helper`（空参数返回帮助文案） |
| `msgservice` | 各查询指令的业务实现，`register.go` 统一注册指令 |
| `dao` | MySQL 访问 + 进程内缓存（`cache*` 全局变量）及 `Reload*` 方法 |
| `data/model` | 入库模型（GORM，表结构见 `data/migrate/*.sql`） |
| `data/gamedata` | 图鉴网 `data.min.json` 的反序列化结构 |
| `data/migrate` | 各表建表 SQL |
| `pkg/kit` | 通用小工具（切片、分页、正则回显、序号等） |

## 消息处理流程

1. `bot/qbot` 收到 `GROUP_AT_MESSAGE_CREATE` 事件，交给 `scheduler`。
2. `GroupAtMessageHandlerScheduler.Handler` 在 goroutine 中执行：按 `msg.Id` 去重（1 小时窗口）→ 按指令前缀匹配 → 剥离指令前缀后的剩余文本放入 `msg.Content` → 依次执行全局中间件和指令中间件 → 业务 handler。
3. 业务 handler 通过 `api.PostGroupMessage` 回复；回复需带上 `MsgId: msg.Id` 与 `MsgSeq: kit.Seq(ctx)`。
4. handler 内部记录错误日志并返回 `nil` 属正常，返回非 `nil` 仅打印日志。

## 约定与注意事项

- 所有面向用户的回复、帮助文案、日志均为简体中文；错误信息尽量友好（如「诶? 似乎查无此厨哦!」）。
- 查询指令需在 `msgservice/register.go` 中注册，并在 `msgservice/helper.go` 补充帮助文案；帮助文案中的示例要与实际支持的参数一致。
- 查询类指令的参数通常以空格分隔，支持 `p<数字>` 分页，支持 `%` 作为模糊匹配通配符（通过 `strings.ReplaceAll(arg, "%", ".*")` 编译正则实现）。
- 多结果输出统一用 `kit.PaginationOutput`；单条详情用自定义 `generateXxxMessage` 返回 `openapi.PostGroupMessageReq`。
- DAO 采用「全局缓存 + 懒加载」：`ListAllXxx` 等接口在缓存为空时调用 `ReloadXxx(ctx)`；新增数据表时需同时实现 `ReloadXxx` 并将其加入 `dao.ReloadAllCache`。
- 数据更新指令 `/更新` 由管理员触发：拉取远端 `data.min.json`，每个表在事务中 `truncate` 后全量写入，结束后调用 `dao.ReloadAllCache`。修改导入逻辑时注意保持该事务-缓存模式。
- 错误包装优先使用 `github.com/pkg/errors` 的 `errors.Wrap`，日志使用 `logrus`（带 request context 时用 `logrus.WithContext(ctx)`）。
- 不要提交 `yeji-bot` 二进制、`config/config.ini`、`.idea`、`tmp` 等本地文件。
- 保持改动聚焦，沿用现有代码风格（如参数解析用 `switch` + `kit.SliceContains`、`kit.SliceFilter` 等），不要引入不必要的新依赖。

## 新增查询指令清单

1. 在 `msgservice/<功能>.go` 实现 `QueryXxx` 及解析/过滤/格式化辅助函数。
2. 在 `msgservice/helper.go` 增加 `xxxHelperStr()`。
3. 在 `msgservice/register.go` 用 `s.Register("/指令", QueryXxx).Middlewares(middleware.Helper(xxxHelperStr()))` 注册；需要权限的用 `middleware.MustAdmin()`。
4. 若涉及新数据表：补充 `data/gamedata` 结构、`data/model`、`data/migrate` SQL、`dao` 的 `ReloadXxx` 与查询函数，并接入 `msgservice/update.go` 与 `dao.ReloadAllCache`。
5. 运行 `go build ./...` 和 `go vet ./...` 验证。
