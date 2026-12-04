# catdog
CATDOG is a pet tracking project with a Go backend and a WeChat Mini Program for pairing trackers, viewing pet locations, and replaying past routes.

## PR-01 微信登录

Go 服务在 `server/`。Vue 3 + uni-app 前端的源码在 `miniprogram/src/`。首版用微信账号登录。首次登录确认协议，后端以 AppID 和 OpenID 识别账号，再次登录沿用原用户 ID。会话有效期为一小时，数据库保存令牌的哈希。首版小程序页面无需手机号授权，已有账号的脱敏手机号会保留。

### 运行 Go 服务

准备 Go 1.25 或更新版本和一个独立的 PostgreSQL 开发库。将下面三个变量设为本机测试配置。使用运行服务的账号初始化数据库，服务首次启动时会创建用户和会话表。

```powershell
$env:CATDOG_DATABASE_URL = 'postgres://catdog:password@127.0.0.1:5432/catdog?sslmode=disable'
$env:CATDOG_WECHAT_APP_ID = '<微信测试 AppID>'
$env:CATDOG_WECHAT_APP_SECRET = '<微信测试 AppSecret>'
$env:CATDOG_AGREEMENT_VERSION = 'dev-v1'
$env:CATDOG_PRIVACY_VERSION = 'dev-v1'
Set-Location server
go run ./cmd/catdog
```

默认监听 `127.0.0.1:8080`。可通过 `CATDOG_LISTEN_ADDR` 修改监听地址。协议版本默认均为 `v1`，可用 `CATDOG_AGREEMENT_VERSION` 和 `CATDOG_PRIVACY_VERSION` 修改。上面的 `dev-v1` 对应本机联调说明，正式环境使用 `miniprogram/src/config.js` 中的协议版本。

### 调试微信小程序

在另一个 PowerShell 终端，从仓库根目录运行：

```powershell
Set-Location miniprogram
npm ci
npm run dev:mp-weixin
```

1. 保持编译终端运行。在微信开发者工具打开 `miniprogram/`，项目会加载 `dist/dev/mp-weixin/` 的编译结果。微信端 AppID 使用 Go 服务配置的同一 AppID，可在项目的 `project.config.json` 和 `src/manifest.json` 中配置。
2. 本机模拟器使用默认 HTTP 地址时，可在开发者工具的本地设置中关闭合法域名校验。开发版连接本机 Go 服务时可以阅读并确认「本地联调说明」。
3. 依次调试首次确认并登录、再次登录和退出。正式环境在 `miniprogram/src/config.js` 中设置用户协议的 HTTPS 地址和后端 API 地址，同时在微信公众平台配置用户隐私保护指引。真机联调使用已加入小程序请求域名的 HTTPS 地址。

`npm run build:mp-weixin` 生成微信发布编译产物。`npm run build:app` 生成 App 打包资源，App 登录和真机验收安排在对应 App 功能迭代。

在 `server/` 运行 `go test ./...` 可以重复验证登录和退出接口，微信请求会由本地测试替代。将 `CATDOG_TEST_DATABASE_URL` 指向有建 schema 权限的独立测试库后，同一命令还会验证并发登录、会话持久化和过期。

## PR-02 宠物首页与首次绑定

使用新的 Go 服务进程启动后，小程序登录成功会打开宠物首页。首次启动会创建宠物、设备和绑定所需的表。

在设置好 `CATDOG_DATABASE_URL` 的 `server/` 终端登记一台联调设备。将生成的绑定码文本用于制作联调二维码。

```powershell
$testTracker = go run ./cmd/catdog seed-device --serial PT-3056 | ConvertFrom-Json
$testTracker.deviceCode | Set-Clipboard
```

登录后点击右下角「+」，再点「扫码添加」。测试二维码或条形码应包含绑定码文本。取消扫码或校验未通过时会停留在添加设备页。通过校验后填写宠物名字，点击头像可从手机相册或微信开发者工具的本地文件窗口选一张 JPG 或 PNG 图片。选图后先预览，点击「完成绑定」时保存。回到首页可看到新宠物和设备编号。测试设备已绑定或编号已登记时，使用一个新的编号登记另一台测试设备。

更新带头像上传的 Go 代码后，在已设置环境变量的终端重启服务。服务端启动时会创建头像表，上传的照片与首次绑定一起保存，关联账号登录后可从首页加载。正式环境需要在微信公众平台的用户隐私保护指引中声明所选照片用于宠物头像，并为后端 HTTPS 地址配置上传和下载文件的合法域名。

## PR-06 管理设备、换绑与解绑

从已绑定宠物卡片进入「管理设备」，可查看和复制设备编号。点击「更换定位器」后扫描新设备的绑定码。校验通过后会在同一事务中结束旧绑定并建立新绑定，宠物资料和头像继续使用原档案。换绑成功会返回首页并刷新设备信息，再打开「管理设备」可以核对新编号。

在「管理设备」中确认解除绑定后，首页会保留宠物卡片并标记「未绑定设备」。点卡片的「绑定设备」即可重新扫描。已解绑设备的原二维码可由最近一次绑定该设备的同一账号重新使用。换绑联调可用上面的登记命令，以新设备编号生成另一个测试二维码。

## PR-07 从首页移除宠物卡片

点击未绑定宠物卡片右侧的三点按钮，确认「移除」后，首页会隐藏该宠物的卡片。宠物档案、头像和历史绑定保留。已绑定的宠物需先解除设备绑定。

## 宠物定位页联调

从首页已绑定的宠物卡片点击「查看位置」，可打开该宠物的定位页。微信小程序使用内置腾讯地图。拖动底部面板的把手或宠物信息区域可以展开、折叠。没有设备上报时，地图只展示默认视野。

底部「定位」标签优先显示当前账号上次从首页主动查看的已绑定宠物。没有可用的查看记录时，在当前页提示从首页选择宠物；没有已绑定的定位器时，在当前页提示添加或绑定。

真实数据接入 `miniprogram/src/services/location.js` 的 `fetchTrackerSnapshot({ deviceId, accessToken })`。以当前宠物的绑定设备为单位返回电量百分比 `batteryPct`、信号格数 `signalBars`（0–4）和最新定位 `position`。缺失值用 `null`。定位包含 GCJ-02 的 `latitude`、`longitude`，以及可缺省的 `address` 和 ISO 8601 格式的 `recordedAt`。
