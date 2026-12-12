# 运行一份共享服务

客户端设置中的服务地址决定票据保存位置。同一台主机只运行一个服务实例。正式票夹不能放在程序安装目录或多台电脑同时写入的同步盘里。

## 选取服务程序

| 所在主机 | Web 包中的程序 |
| --- | --- |
| Apple 芯片 Mac | caiji-server |
| Intel Mac | caiji-server-mac-amd64 |
| Linux x86-64 | caiji-server-linux-amd64 |
| Linux ARM64 | caiji-server-linux-arm64 |
| Windows x64 | caiji-server-windows-amd64.exe |

Web 包内程序均自带网页、数据和识别资源，无需安装 Node、Go 或其他数据库。一般只需部署其中一个。Mac 和 Linux 解压后保留可执行权限。以下例子统一把所选程序命名为 `caiji-server`。

## 本机使用

直接启动 `./caiji-server`，然后打开 [本机首页](http://127.0.0.1:17939/)。和同一系统用户的桌面客户端使用相同默认路径。先开独立服务，再开桌面端，桌面端退出后网页仍然可以访问。结束独立服务时按 Ctrl+C。

| 系统 | 默认资料目录 |
| --- | --- |
| macOS | `~/Library/Application Support/Caiji` |
| Windows | `%APPDATA%\Caiji` |
| Linux | `$XDG_CONFIG_HOME/Caiji` 或 `~/.config/Caiji` |

单独指定目录时，后续备份、同步、重启均需继续使用同一个 `-data`。桌面端保存服务地址，账户与票据以对应服务为准。

## 在自己的 Linux 主机上长期运行

下面是可选部署示例。本项目交付时只在本机启动，没有上传到外网服务器或改动系统服务。主机需能访问两个官方数据源，并有可用 HTTPS 域名或受控的私有网络。不要直接公开 HTTP 端口。

1. 上传适合主机架构的独立服务程序和本目录下的 `caiji.service`。确认目标文件没有被其他服务使用。以下示例在解压包的根目录执行，以 amd64 为例。

```sh
sudo install -m 755 caiji-server-linux-amd64 /usr/local/bin/caiji-server
sudo install -m 644 deploy/caiji.service /etc/systemd/system/caiji.service
sudo systemctl daemon-reload
sudo systemctl enable --now caiji.service
sudo systemctl status caiji.service
```

2. 服务仅监听服务器回环地址。**在开放对外代理之前**，从自己的电脑建立临时转发，将示例主机名和用户名替换成你已有的登录信息。

```sh
ssh -N -L 127.0.0.1:27939:127.0.0.1:17939 user@your-server
```

3. 用浏览器打开 [转发后的首页](http://127.0.0.1:27939/)，设置私人密码。完成后关闭隧道。服务会拒绝在非回环监听地址上初始化。先运行代理可能使远程请求也被识别为本机请求，务必按顺序操作。
4. 将 `Caddyfile.example` 内的站点块加入已有 Caddy 配置，换成你控制的域名，校验后再加载。示例将上游 Host 设置成本地地址并传递原始 HTTPS 协议。保持站点根路径部署。不要在代理日志记录请求正文、Cookie 或认证内容。优先限制为自己使用的网络。开奖与临时核对可匿名访问，个人记录须登录。
5. Mac 和 Windows 在“设置”填入完整的 `https://你的域名`，手机通过浏览器使用相同网址。用一张真实的纸票测试两地录入和查询。首次切换前先备份旧票夹。

使用 systemd 示例时数据目录为 `/var/lib/caiji`，由服务管理。停机升级前先导出备份，保留该目录。外部 DNS、证书、反向代理、系统服务和可用性由部署方管理。站点部署示例未在你的服务器上执行。

## 备份和恢复

- **日常迁移** 在旧服务导出个人 JSON，在新服务初始化后导入。支持 64 MB 以内文件，按记录编号查重，每 20 条一个事务。导入中断时重新选文件即可，前面成功的批次会自动跳过。不会覆盖同编号的较新消息。JSON 不包含登录会话、公告修订或每次编辑前的版本。
- **完整备份** 使用可执行文件的 `-backup` 参数创建新的 SQLite 快照，可在服务运行时执行。备份路径必须不存在，目标目录应只允许本人访问。系统服务示例需要有权访问服务数据目录的系统用户来执行。快照含私人资料、账户密码散列与会话摘要，请加密保管，避免交给他人。

```sh
./caiji-server -data ./my-data -backup ./caiji-backup.sqlite
```

- **整库恢复** 先将原服务停止并保留原目录。把快照复制到一个新的空目录并命名为 `caiji.sqlite`。在新端口、仅本机模式下复核票数、收支和最近公告，验证完成后再指向新目录。切勿在运行中直接替换数据库，或混用不同备份的 WAL、SHM 文件。整库恢复会带回快照当时的设备会话，应在设置里撤销不再使用的设备。

```sh
mkdir -m 700 ./caiji-restore
cp ./caiji-backup.sqlite ./caiji-restore/caiji.sqlite
./caiji-server -data ./caiji-restore -addr 127.0.0.1:27939 -no-sync
```

- **升级至 1.1.0** 先备份，停止旧服务，替换程序后沿用原数据目录。启动时自动添加补档进度表。共享模式下请先升级服务端，再升级桌面端或刷新浏览器。补档进度属于服务端，所有已登录的设备可以查看、暂停和继续。仅个人 JSON 迁移不包含开奖档案和进度。
- **补档** 登录并在“设置 → 数据来源”选择“一键拉取全部历史”。每轮补一页，至少间隔 5 秒。运行中的任务在正常重启后从上次成功的页继续。服务端须保持运行并可访问福彩及体彩公开数据。批量初始化也可用 `./caiji-server -data ./my-data -sync-once -pages 4`，只读取每个彩种的前四页后退出。请避免在同一目录运行多个服务。
- **临时离线** `-no-sync` 关闭定时抓取，并把进行中的历史任务标记为暂停。仍能查阅本地数据库，主动发起同步或恢复补档。远端客户端离线时未保存表单留在当前窗口，关闭会丢失。
