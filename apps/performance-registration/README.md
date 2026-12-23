# SuperStar

面向手机和桌面的演出管理应用，涵盖演出订单、意向客户、报价和统计。Vue 3、TypeScript 和 Vite 构建前端，Supabase 提供邮箱登录及 PostgreSQL 数据存储。界面以 [UI 定稿](UI-DESIGN.md) 为准。

## 本地预览

在当前目录运行 `pnpm install --frozen-lockfile` 和 `pnpm dev`。访问终端显示的地址并附加 `?demo=1`，可用虚构数据试用。演示数据放在内存中，刷新即重置。生产构建不会启用演示模式。

## 接入 Supabase

1. 在项目的 SQL Editor 中执行 [迁移脚本](supabase/migrations/202612070001_performance_registrations.sql)。如果已有 SuperStar 同步项目，也可以在该项目中新建这套独立的数据表。
2. 在 Authentication 中关闭新用户公开注册，再手动创建一个邮箱和密码账号。登录账号的 UUID 可在 Authentication 的用户列表查看。
3. 把 UUID 加入授权表。登录后的用户只能读写自己创建的登记。

   ```sql
   insert into performance_registration_private.allowed_users (user_id)
   values ('替换成登录用户的 UUID');
   ```

4. 将 `.env.example` 复制为 `.env.local`，填入项目 HTTPS 地址和可公开的 Publishable Key。密钥可在 Supabase 项目的 Connect 对话框查看。浏览器构建只使用 Publishable Key。
5. 运行 `pnpm dev`，使用原始网址登录，新增一条测试登记，重新打开后核对数据。

场次及开票时间统一使用中国时间。开票轮次为可选正整数。客户手机号和微信号分开保存，至少填写一项。费用以整数分保存。意向转正式在一次数据库事务里完成。SuperStar 旧记录的预检和分摊方法见 [客户登记导入](supabase/import/README.md)。

## Cloudflare Pages

将 Pages 项目的根目录设为 `apps/performance-registration`，构建命令设为 `pnpm build`，输出目录设为 `dist`。在 Pages 的构建环境变量内设置 `VITE_SUPABASE_URL` 与 `VITE_SUPABASE_PUBLISHABLE_KEY`。应用只需静态托管。若改用 Supabase 自定义域名，在 [响应头配置](public/_headers) 的 `connect-src` 添加该域名。

## v0.5.0 客户报价

构建时保留仓库内 packages/quotation-engine，两个应用都通过 pnpm link: 相对路径引用它。进入「报价」即可使用内置引擎；在「规则包与本机历史」导入同引擎版本的研习室 JSON，替换当前模板，下次解析生效。更换设备或浏览器需再次导入。规则和最近 30 份手动保存的报价按账号保存在当前浏览器或应用本机存储中；演示账号也仅保存在当前设备，清除应用数据后丢失。订单演示数据仍只在内存中。

粘贴原文并解析，默认零加价。筛选后批量操作只影响可见且勾选的行。直接编辑客户价可低于成本，区间请输入两个端点，如 400-500。预览选中生成逐项文本；预览全部按原排版替换价格，包括未勾选项及原有说明。复制前请核对预览。未解决的异常会阻止复制。未接入云端自动同步。

### DeepSeek AI 解析

点击「解析报价」左侧的「AI解析」，整份原文交给 DeepSeek 理解，返回结构化候选，核对后采用。程序只整理字段和金额的通用格式，不按具体供应商样本重新猜价。有歧义的条目保留警告，不静默丢弃；附加费用保留在备注中。AI 报价预览根据确认后的表格生成。传统规则解析仍保留。

Supabase 控制台：Edge Functions → Secrets，添加 `DEEPSEEK_API_KEY`，值为 DeepSeek 官方开放平台创建的 API Key（百炼密钥不能用于 DeepSeek）。可选 `DEEPSEEK_MODEL` 覆盖默认的 `deepseek-flash` 模型。

打开 `quotation-ai-parse` 的 Code 页面，将本地 `supabase/functions/quotation-ai-parse/index.ts` 完整复制到编辑器，点击 Deploy updates。函数为单文件，不需要增加其他文件。然后发布新版网页或打包 APK。旧的 `DASHSCOPE_API_KEY` 已不再使用。

也可以通过已关联项目的 CLI 发布：

```sh
supabase secrets set DEEPSEEK_API_KEY=你的DeepSeekAPIKey
supabase functions deploy quotation-ai-parse
```

密钥仅保存在 Supabase Secrets，不放入前端或 APK。函数要求有效的已登录用户及现有应用授权。接口使用 DeepSeek Chat Completions JSON 模式；余额不足、密钥错误、限流、超时、返回截断会给出具体提示。未配置服务端时，本地规则解析仍可使用。

本地契约测试：`node --test supabase/functions/quotation-ai-parse/result.test.mjs`。该测试不调用真实模型，不代表模型解析准确率；正式配置密钥后仍需使用真实报价核对。
