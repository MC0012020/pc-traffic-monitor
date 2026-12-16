# V3.13.27

- 新增按本地自然日累计各程序上传、下载字节，保留最近 90 天。仅统计升级后运行期间，程序界面不变。
- `/api/processes/history?start=YYYY-MM-DD&end=YYYY-MM-DD`：含首尾的区间累计，默认今天，限最近 90 天。按程序文件名合并，下载、上传、合计字节按合计排名前 20。sampled_dates 为有采样的日期，samples 为采样次数，first_sample、last_sample 标明首末采样，不能视为全天覆盖。unattributed_bytes 为无法归属的字节。与今日全机统计共用 daily.json，不保存路径和目标地址。
- Windows x64 未签名预发布。
