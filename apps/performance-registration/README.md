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
