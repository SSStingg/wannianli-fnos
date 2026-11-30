# 万年历 · 飞牛 fnOS 原生版

把万年历（cal.31tu.com）移植为飞牛 OS 原生应用：桌面点开即用，不开新窗口，
不占端口，走飞牛统一网关（内网/公网打开飞牛 APP 都能用）。

## 功能

- **万年历**：公历、农历、节气、节日、宜忌，一天一页
- **历史上的今天**：每天的历史事件
- **时辰吉凶**：当天各时辰的宜忌
- **提醒事项**：自定义提醒，到点推送
- **推送**：Telegram / 钉钉 / Server酱，节日/节气前一天 20:00 与当天 07:00 各推一次

## 截图

![主界面](docs/screenshots/01-calendar.png)

![历史上的今天与时辰吉凶](docs/screenshots/02-history-time.png)

![提醒事项](docs/screenshots/03-reminders.png)

![推送设置](docs/screenshots/04-push-settings.png)

![添加提醒](docs/screenshots/05-add-reminder.png)

## 做法

- **单 Go 二进制**（静态，约 15MB）：内嵌全部前端（日历、节日、历史页），
  同时跑 `/api` 后端 + 每分钟提醒检查。常驻内存只有几 MB。
- **无数据库**：数据只存一个 `data.json`（提醒、推送设置、推送记录），
  原子写盘（临时文件 + 改名）+ 一份 `.bak` 备份，长期保存不丢。
- **无登录**：飞牛个人版，点开即用；登录/注册/退出界面已去掉。
- **网关模式**：只监听 unix socket（`app.sock`），飞牛网关把 `/app/wannianli`
  代理进来，不占 TCP 端口，不用反代。内网、公网（飞牛 APP 远程）都能打开。
- **提醒推送**：Telegram / 钉钉 / Server酱三通道，与公开站同一套逻辑
  （自定义提醒 + 节日/节气前一天 20:00 与当天 07:00 各一次，失败 5 分钟
  重试、最多 11 次）。农历与节气算法与 Worker 版逐行对过，2026 年全对。

## 构建

```bash
./build.sh   # 产出 wannianli.fpk（约 7MB）
```

## 安装

飞牛应用中心 → 右上角「手动安装」→ 选择 `wannianli.fpk`。
装好后桌面出现「万年历」图标，点开即用。

数据目录：应用的 data-share（`wannianli/data/data.json`）。
卸载重装会清空数据（全新安装，不迁移公开站数据）。

## 文件

- `src/`：Go 源码（main/store/lunar/due/push/api）+ 前端（`frontend/`，由
  公开站 `public/` 复制，仅改了页眉登录态显示）
- `src/lunar_test.go`：2026 年节气/节日与 JS Worker 版逐行比对的测试
- `package/`：fpk 包源（manifest、ui/config、cmd 启动脚本、图标）

## 版本

- v1.0.8（2026-11-27）：当前版本
- v1.0.0（2026-11-26）：首版

## 开源协议

GNU General Public License v3.0（GPL-3.0），见 [LICENSE](LICENSE)。
