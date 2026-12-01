# V3

修正 Clash/Mihomo TUN 与 Fake-IP 流量被 ETW 和 Clash API 双路重复计入的问题。Clash API 在线时由 API 统计代理及 DIRECT 流量；已识别的 TUN ETW 副本不再重复计入本地。API 离线时将已识别的 TUN 流量归入未归类。仅识别名称含 Clash/Mihomo 的虚拟接口，不屏蔽其他 VPN 或普通网卡。保留现有界面、自动更新和其他统计逻辑。仍为未签名预发布；实际用户环境中的 TUN 路由仍需验证。
