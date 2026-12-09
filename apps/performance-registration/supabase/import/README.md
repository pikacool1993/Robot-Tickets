# SuperStar 客户登记导入

这份一次性导入脚本适用于旧表 `public.performance_customers` 与新表 `public.performance_registrations` 位于同一个 Supabase 项目。先完成网页登记的数据库迁移并开通网页账号。源数据以 SuperStar 已同步到云端的记录为准。

在 Supabase SQL Editor 新建查询，粘贴并运行 [preview_superstar_import.sql](preview_superstar_import.sql) 全文。结果给出可导入数量、已删除数量、应收和利润合计，以及 `skipped_details` 中需要核对的 UUID 和原因。预检输出不含联系方式和证件号码。

核对完成后，打开 [import_superstar.sql](import_superstar.sql)。找到 `target constant uuid := null;`，将 `null` 换成带单引号的网页账号 UUID，再执行全文。同一 UUID 已存在时跳过。导入与留档在同一事务中完成，原表保持原样。留档存放原始 JSON、时间戳和版本，网页账号无访问权限。

整单应收沿用旧系统的票面价（缺失时取成本）加代拍费加利润。已有可靠逐人收费或统一单价的早期记录保留原来的收费分布。只有整单金额时，先转成整数分，再按人数分别分摊应收和利润。余数从原观演人顺序的第一位起逐分分配，负利润也保持合计一致。例：1,900.01 元、利润 -270.01 元，两人分得 950.01 / 950.00 元，利润 -135.01 / -135.00 元。

只有实收、无法确认应收的记录需要人工核对。旧「部分出票」只有同时记录了已出票和待出票人员时才自动导入。出票失败、已取消和网页无法表达的意向状态也留待核对。已软删除的记录会跳过。脚本只导入演出客户表。
