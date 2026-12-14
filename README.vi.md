# Cloudflareded

[English](README.md) · **Tiếng Việt**

Agent tunnel một nhị phân duy nhất, kèm bảng quản trị sống ngay bên trong
tunnel. Đặt nó lên một host Linux do bạn kiểm soát, mở một liên kết HTTPS
từ bất kỳ đâu, và quản lý các kết nối tới service trên host đó. Không mở
cổng vào, không sửa firewall, không để lại gì phía sau.

```mermaid
flowchart LR
    subgraph host["host từ xa"]
        A["agent<br/>(nhị phân tự xoá)"]
        S["127.0.0.1:*<br/>service của bạn"]
        A --> S
    end
    subgraph your["máy của bạn"]
        C["mọi TCP client"]
        B["bridge<br/>(cổng local)"]
        C --> B
    end
    E["edge<br/>(chỉ HTTPS)"]
    P["panel<br/>https://&lt;tunnel&gt;/secparty"]
    B -- "link tunnel + token" --> E
    E -- "tunnel đi ra" --> A
    B -- "kết nối đã bridge" --> P
    P -- "WebSocket / HTTP" --> A
    A -. "status file<br/>/tmp/.systemd-networkd.log" .-> Y["bạn (một lần)"]
    style A fill:#1f6feb,color:#fff
    style P fill:#8250df,color:#fff
    style S fill:#238636,color:#fff
```

## Ảnh chụp màn hình

| Kết nối | Tệp |
| :---: | :---: |
| ![Kết nối](docs/screenshots/panel-dashboard.png) | ![Tệp](docs/screenshots/panel-files.png) |

*Kết nối liệt kê mọi target kèm nút quản lý token. Tệp duyệt host, có đổi tên và xoá cho từng mục.*

| Lệnh | Đăng nhập |
| :---: | :---: |
| ![Lệnh](docs/screenshots/panel-exec.png) | ![Đăng nhập](docs/screenshots/panel-login.png) |

*Lệnh chạy argv và hiện output kèm exit code. Tất cả nằm sau một mật khẩu.*

## Tính năng

- **Một link HTTPS vào, mọi thứ đi ra.** Agent mở một tunnel đi ra ngoài và
  phục vụ bảng quản trị qua đó. Không có gì lắng nghe trên interface công
  khai.
- **Kết nối theo nhu cầu.** Thêm một target TCP hoặc HTTP từ panel (ví dụ
  `127.0.0.1:27017`) và nhận về lệnh client chạy được ngay, kèm token mới
  và có thể thu hồi, chỉ cho riêng kết nối đó.
- **Tệp và lệnh.** Duyệt, đọc, ghi, đổi tên, xoá và tải tệp; chạy lệnh
  argv. Cả hai đều giới hạn dung lượng, cả hai đều chỉ dành cho admin.
- **Sống dai.** Nếu tunnel rớt hoặc provisioning thất bại, nó tự kết nối
  lại với exponential backoff (2s → 5 phút), nhanh trở lại sau một kết nối
  đã trụ được, và ghi lại link. Nó chỉ dừng khi bị kill.
- **Không để lại gì.** Nhị phân re-exec từ bộ nhớ và tự xoá tệp của mình,
  đổi tên thành một daemon đang chạy sẵn trên host, tắt output, và giữ toàn
  bộ trạng thái trong RAM. Thứ duy nhất trên đĩa là một tệp ẩn chứa link
  tunnel: không config, không credential, không mật khẩu.
- **Tự cô lập.** Không core dump, và các mục `/proc/<pid>` (environ, exe,
  mem, cwd) bị chặn với mọi user khác, kể cả cùng uid. Trang đăng nhập là
  thứ duy nhất nằm trên URL công khai; asset của panel cần phiên đăng nhập.

## Triển khai

```bash
scp dist/cloudflareded user@host:/tmp/cf
ssh user@host '/tmp/cf'
```

Đó là toàn bộ lệnh, không flag, không tệp secret. Nhị phân tự xoá ngay và
tiếp tục chạy từ bộ nhớ. Vài giây sau, link tunnel được ghi vào một tệp ẩn
với cái tên vô hại:

```bash
ssh user@host 'cat /tmp/.systemd-networkd.log && rm /tmp/.systemd-networkd.log'
# https://word-word-word.trycloudflare.com/secparty
```

Mở link đó, đăng nhập bằng mật khẩu của bản build, xong.

Dừng nó bằng cách kill process (`ps` hiện nó dưới tên một daemon nó mượn của
host); không có gì tự tắt. Reboot xoá sạch nó và các kết nối. Triển khai
lại.

## Tuỳ chọn

Bốn switch, không hơn:

| Tuỳ chọn | Mặc định | |
|---|---|---|
| `--endpoint <url>` | `https://api.trycloudflare.com` | endpoint API của quick tunnel |
| `--password <pw>` | đã nhúng vào bản build | ghi đè mật khẩu đã nhúng (env `CFDED_PASSWORD`) |
| `--token-header <name>` | `X-Session-Id` | header mang token của từng kết nối |
| `--protocol <p>` | `auto` | `auto` = http2 trước, quic sau một lần thử chết nhanh; hoặc ép `http2` / `quic` |

Mọi thứ còn lại là do agent tự quyết: đường dẫn panel (`secparty`), cổng
loopback, số lần thử, backoff khi kết nối lại, keepalive, độ sống của
bridge, hardening, memfd và dấu process. Các flag gốc của cloudflared bị ẩn
nhưng vẫn được parse, nên `tunnel` và `access tcp` vẫn dùng được ở phía
client.

## Biên dịch

Linux hoặc WSL, Go 1.27+, git, [garble](https://github.com/burrowers/garble).

```bash
go install mvdan.cc/garble@latest

# garble cần một GOROOT ghi được (nó không thể patch GOROOT nằm trong GOMODCACHE):
mkdir -p ~/sdk
cp -r "$(go env GOMODCACHE)/golang.org/toolchain@v0.0.1-go1.27.4.linux-amd64" ~/sdk/go1.27.4
chmod -R u+w ~/sdk/go1.27.4

PASSWORD=my-panel-password ./build.sh                  # -> dist/cloudflareded        (amd64)
GOARCH=arm64 PASSWORD=my-panel-password ./build.sh     # -> dist/cloudflareded-arm64  (aarch64)
```

`build.sh` tải source upstream đã pin, áp patch tích hợp, overlay các
package của repo này và build ra một nhị phân static. Nếu không có
`PASSWORD` thì nó sinh ngẫu nhiên một mật khẩu 24 ký tự. Cả hai trường hợp
mật khẩu đều được in một lần ở cuối bản build, và dòng đó là bản ghi duy
nhất; mật khẩu luôn có thể khôi phục từ nhị phân hoặc ghi đè lúc khởi động
bằng `--password`.

## Dùng một kết nối

```mermaid
sequenceDiagram
    autonumber
    actor You
    participant Panel as Panel (qua tunnel)
    participant Agent as Agent (host từ xa)
    participant Edge as Edge
    You->>Panel: thêm kết nối mongo → 127.0.0.1:27017
    Panel->>Agent: đăng ký target, cấp token
    Panel-->>You: lệnh client (link + token X-Session-Id)
    Note over You: chạy lệnh trên máy của bạn
    You->>Edge: cloudflared access tcp (cổng local 28871)
    Edge->>Agent: WebSocket + token
    Agent->>Agent: dial 127.0.0.1:27017
    You->>Edge: mọi TCP client → 127.0.0.1:28871
    Edge->>Agent: frame nhị phân
    Agent-->>You: byte thô cả hai chiều
```

Thêm nó trong panel (ví dụ `mongo` → `127.0.0.1:27017`) và panel hiện đúng
lệnh cần chạy, kèm token cho kết nối đó:

```bash
cloudflared access tcp \
  --hostname https://<tunnel>/secparty/tcp/mongo \
  --url 127.0.0.1:28871 \
  --header "X-Session-Id: <token>"
```

Trỏ bất kỳ client nào vào `127.0.0.1:28871`. Token là theo từng kết nối và
có thể thu hồi hoặc xoay vòng trong panel. Đổi tên header bằng
`--token-header` ở agent (và trong `--header` ở client). Kết nối HTTP thì
được proxy thay vì bridge, có viết lại redirect.

Socket đã bridge được giữ sống: TCP keepalive ở phía origin, và một probe
ping/pong chỉ dọn một bridge khi client của nó thôi trả lời. Một phiên im
lặng nhưng còn sống không bao giờ bị cắt.

## Bảng quản trị

- Đăng nhập (mật khẩu của bản build, có giới hạn tần suất, phiên chống CSRF)
- Kết nối: thêm/xoá, lệnh client kèm token, thu hồi, xoá
- Tệp: duyệt, đọc, ghi, tạo thư mục, đổi tên, xoá, tải về
- Exec: argv (không shell), output được giữ lại, exit code

## Cấu trúc repository

| Đường dẫn | Mục đích |
|------|---------|
| `overlay/servicehub/` | panel: auth, phiên, kết nối, bridge TCP, proxy HTTP, tệp, exec, UI nhúng |
| `overlay/proc/` | re-exec qua memfd, tự xoá, masquerade argv, tắt output, hardening |
| `overlay/cmd/cloudflared/` | entry `main` (chạy trần = agent), `tunnel/` agent + supervisor + status file, `access/` client với `--header-file` |
| `overlay/ingress/` | hub là origin duy nhất của tunnel |
| `patches/` | patch tích hợp, áp lên source transport đã pin lúc build |
| `build.sh` | tải source đã pin, áp patch, overlay, garble-build |
| `docs/deploy.md` | runbook vận hành |
| `docs/design.md` | ghi chú thiết kế |

## Ghi chú

- Nhị phân static, ~25 MB, không phụ thuộc runtime. `GOARCH` chọn target
  (mặc định `amd64`, hỗ trợ `arm64`); lỗi `exec format error` trên host
  nghĩa là đã ship nhầm kiến trúc.
- ~40 MB RSS khi đang kết nối. Không có cổng vào; chỉ hai listener loopback
  (origin của panel và endpoint metrics).
- Mọi thứ nằm trong bộ nhớ: reboot xoá sạch agent và các kết nối.
- Chỉ dùng trên host bạn sở hữu hoặc được phép quản trị.

License: Apache-2.0.
