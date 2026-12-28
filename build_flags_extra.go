package main

// 二次开发私有开关（与官方 custom 构建标签相互独立）。
//
// DisableAutoUpdate = true 时：
//   - 启动检查、定时检查、手动检查一律在 SystemService.CheckUpdate 入口被拦截；
//   - 不访问 GitHub 更新接口、不下载更新包、不替换 .app / 可执行文件。
//
// 与 `-tags custom` 的区别：custom 构建还会隐藏“关于”菜单、去掉 OKX/合约相关功能；
// 本开关只关更新，其余功能（含合约、关于页）保持完整。
//
// 恢复官方更新行为：把下面的 true 改成 false 重新编译即可。
const DisableAutoUpdate = true

// FreeEdition = true 时启用免费版形态：
//   - EffectiveSponsorVipStatus() 直接返回「VIP2 有效」，不再解析/校验赞助码，
//     因此 K 线分析、订单流日报、后台信号监控等 VIP2 门控全部开放；
//   - CheckSponsorCode 不再做签名/有效期校验，填不填赞助码都不影响使用（返回明确提示）。
//
// 注意：这是本 fork 的产品形态选择，不是伪造赞助码签名；原作者 GitHub 发布版不受影响。
// 恢复官方赞助校验：把下面的 true 改成 false 重新编译即可。
const FreeEdition = true
