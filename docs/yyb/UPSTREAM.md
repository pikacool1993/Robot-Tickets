# YYB Enhanced 来源与定制

local-agent 使用 protocol-services/yyb-enhanced。local-agent-season 继续使用 protocol-services/yyb。

- 上游仓库为 git@github.com:525815266/YYB-Go-Enhanced.git。
- 引入版本为 v0.3.22。
- 固定提交为 90d5c979b7a2c8353b057064c79d6cb2c3f804fa。
- 引入日期为 2026-12-14。
- 独立克隆 protocol-services/YYB-Go-Enhanced 仅作参考，继续被 Git 忽略。
- 正式目录复制该提交的全部跟踪文件，不包含 .git、运行数据或本地环境文件。

本次同步 v0.3.22，修复应用宝 HTTP 403 授权回调，新增每账号设备 GUID 生成、登记和复用。来源为上游提交 90d5c979b7a2c8353b057064c79d6cb2c3f804fa（2026-12-14）。

第一阶段接入内容

- local-agent/build.ps1 从新目录构建，交付路径仍为 protocols/yyb/yyb-go.exe。
- internal/httpapi/robot.go 独立提供受管控制接口。仅受管进程注册接口，同时校验直连来源为 loopback 和进程 Bearer 令牌。
- 原生浏览器登录和管理接口保持原样。客户端通过 /robot 下的扫码、确认、同步、删除、业务调用接口使用原生处理函数。
- 头像使用限定账号和用途的 HMAC 签名，不在 URL 中暴露进程令牌。
- cmd/yyb-go/main.go 接受 Robot 全局代理环境配置，受管进程的协议自动化接口使用进程令牌。
- local-agent 的 YYB 定时检查改为读取本地账号状态，刷新凭据由 Enhanced 自身调度。动态代理的保活限制沿用上游。
- session_only 在客户端暂显示为未知，保留上游已有会话可调用的语义，后续账号状态界面再细化。

代理管理与验证

- 独立模块 packages/proxyconfig 通过本机受管接口复用 Enhanced 配置处理逻辑。IP 池默认显示业务 IP 池，协议代理页支持配置档、出口测试和账号设置。侧栏提供后台入口。
- 代理配置沿用 Enhanced 数据库和 API，不增加另一份配置数据库。
- 在隔离数据库中验证了客户端和后台共享增删改结果。界面测试使用模拟数据。真实扫码、取码和巨量连接仍需测试账号与套餐。
- 原生数据库的供应商 URL 含认证信息。客户端仅展示脱敏结果，未额外加密原生数据库。

更新说明

先在参考克隆中选择明确提交，再更新正式源码，对照上述定制文件和客户端接口执行回归。不要直接以原生发行版二进制覆盖 Robot 受管程序。

授权说明

上游 README 声明基于 SuperNaiBA/YYB_GO，并要求遵守上游授权条款。本次克隆没有独立 LICENSE 文件。保留上游来源说明，正式对外分发前仍需确认授权条件。
