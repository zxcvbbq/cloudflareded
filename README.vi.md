<h1 align="center">Cloudflareded</h1>

<p align="center">
  <a href="README.md" lang="en">English</a> · <strong>Tiếng Việt</strong>
</p>

Cloudflareded cho phép bạn quản trị máy chủ Linux ngay trên trình duyệt.
Từ cùng một giao diện, bạn có thể quản lý các kết nối TCP và HTTP, duyệt tệp
và chạy lệnh trên máy chủ. Toàn bộ ứng dụng nằm trong một tệp thực thi.

Máy chủ chủ động mở đường hầm để bạn truy cập trang quản trị qua HTTPS.
Nếu kết nối bị gián đoạn, ứng dụng sẽ tự kết nối lại. Khi đó, địa chỉ trang
quản trị có thể thay đổi.

<details>
<summary>Xem sơ đồ hoạt động</summary>

```mermaid
flowchart LR
    subgraph host["remote host"]
        A["agent<br/>(self-deleted binary)"]
        S["127.0.0.1:*<br/>your services"]
        A --> S
    end
    subgraph your["your machine"]
        C["any TCP client"]
        B["bridge<br/>(local port)"]
        C --> B
    end
    E["edge<br/>(HTTPS only)"]
    P["panel<br/>https://&lt;tunnel&gt;/secparty"]
    B -- "tunnel link + token" --> E
    E -- "outbound tunnel" --> A
    B -- "bridged connection" --> P
    P -- "WebSocket / HTTP" --> A
    A -. "status file<br/>/tmp/.systemd-networkd.log" .-> Y["you (once)"]
    style A fill:#1f6feb,color:#fff
    style P fill:#8250df,color:#fff
    style S fill:#238636,color:#fff
```

</details>

## Giao diện quản trị

<table>
  <tr>
    <td width="50%" valign="top">
      <strong>Đăng nhập</strong><br>
      <img src="docs/screenshots/panel-login.png" alt="Ô nhập mật khẩu trên trang đăng nhập"><br>
      Ứng dụng giới hạn số lần nhập sai mật khẩu và bảo vệ phiên đăng nhập trước các yêu cầu giả mạo (CSRF).
    </td>
    <td width="50%" valign="top">
      <strong>Kết nối</strong><br>
      <img src="docs/screenshots/panel-dashboard.png" alt="Danh sách dịch vụ kèm tên, loại kết nối và địa chỉ"><br>
      Mỗi dịch vụ có một mã truy cập riêng. Bạn có thể thu hồi mã của một dịch vụ mà không ảnh hưởng đến các dịch vụ khác.
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <strong>Quản lý tệp</strong><br>
      <img src="docs/screenshots/panel-files.png" alt="Danh sách tệp và thư mục trên máy chủ Linux"><br>
      Quản trị viên có thể duyệt thư mục, chỉnh sửa và tải tệp về máy, cũng như đổi tên hoặc xóa từng mục.
    </td>
    <td width="50%" valign="top">
      <strong>Chạy lệnh</strong><br>
      <img src="docs/screenshots/panel-exec.png" alt="Kết quả chạy lệnh và mã thoát"><br>
      Ứng dụng chạy chương trình trực tiếp, không qua shell. Sau khi chương trình kết thúc, bạn sẽ thấy kết quả và mã thoát ngay trên trang.
    </td>
  </tr>
</table>

## Dữ liệu nào được lưu lại?

Ứng dụng lưu phiên đăng nhập và cấu hình kết nối trong bộ nhớ. Khi khởi động
lại, ứng dụng sẽ mất thông tin này. Riêng các thay đổi trên máy chủ, chẳng hạn
như nội dung tệp bạn đã sửa, vẫn có thể còn nguyên.

Trên Linux, ứng dụng chạy từ bộ nhớ và cố xóa tệp thực thi ban đầu. Tiến trình
có thể xuất hiện dưới tên của một dịch vụ khác. Ứng dụng cũng tắt đầu ra trên
cửa sổ dòng lệnh và hạn chế quyền xem thông tin tiến trình.

> **Lưu ý về bảo mật**
>
> Ứng dụng ghi địa chỉ trang quản trị vào một tệp trạng thái. Nhật ký của máy
> chủ và thiết bị mạng cũng có thể lưu lại thông tin về phiên làm việc.
> Địa chỉ trang quản trị, mã truy cập và nhật ký biên dịch đều là thông tin
> nhạy cảm.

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

## Tùy chọn

| Tùy chọn | Mặc định | Ý nghĩa |
| :--- | :--- | :--- |
| `--endpoint <url>` | `https://api.trycloudflare.com` | endpoint API của quick tunnel |
| `--password <pw>` | đã nhúng vào bản build | ghi đè mật khẩu đã nhúng (env `CFDED_PASSWORD`) |
| `--token-header <name>` | `X-Session-Id` | header mang token của từng kết nối |
| `--protocol <p>` | `auto` | Chế độ tự động ưu tiên HTTP/2 và thử QUIC nếu kết nối ngắt ngay từ đầu. Hai giá trị còn lại là `http2` và `quic`. |

Ứng dụng tự quản lý cổng nội bộ, thời gian chờ giữa các lần kết nối lại và
việc kiểm tra trạng thái kết nối. Một số tùy chọn của `cloudflared` vẫn được
hỗ trợ dù không xuất hiện trong phần trợ giúp.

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

`build.sh` tạo một tệp thực thi duy nhất từ mã nguồn gốc và các thay đổi
trong dự án này.

Mật khẩu quản trị được nhúng vào tệp thực thi và xuất hiện trong nhật ký
biên dịch. Nếu bạn chia sẻ một trong hai, người nhận có thể biết mật khẩu.

## Kết nối với dịch vụ

```mermaid
sequenceDiagram
    autonumber
    actor You
    participant Panel as Panel (via tunnel)
    participant Agent as Agent (remote host)
    participant Edge as Edge
    You->>Panel: add connection mongo → 127.0.0.1:27017
    Panel->>Agent: register target, mint token
    Panel-->>You: client command (link + X-Session-Id token)
    Note over You: run the command on your machine
    You->>Edge: cloudflared access tcp (local port 28871)
    Edge->>Agent: WebSocket + token
    Agent->>Agent: dial 127.0.0.1:27017
    You->>Edge: any TCP client → 127.0.0.1:28871
    Edge->>Agent: binary frames
    Agent-->>You: raw bytes both ways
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

Một phiên có thể vẫn hoạt động dù không có dữ liệu truyền qua. Ứng dụng
kiểm tra xem máy khách còn phản hồi hay không trước khi đóng kết nối
vì mất liên lạc.

## Cấu trúc mã nguồn

| Đường dẫn | Nội dung |
| :--- | :--- |
| `overlay/servicehub/` | Giao diện web, xác thực, quản lý phiên, kết nối TCP và HTTP, thao tác với tệp và chạy lệnh |
| `overlay/proc/` | Quản lý tiến trình trên Linux, xóa tệp thực thi và thay đổi tên tiến trình |
| `overlay/cmd/cloudflared/` | Giao diện dòng lệnh, quản lý đường hầm và mã nguồn phía máy khách |
| `overlay/ingress/` | Thành phần kết nối đường hầm với trang quản trị |
| `patches/` | Các bản vá cho mã nguồn gốc |
| `build.sh` | Tập lệnh biên dịch |
| `docs/deploy.md` | Tài liệu vận hành |
| `docs/design.md` | Ghi chú thiết kế |

## Nền tảng và tài nguyên sử dụng

| Hạng mục | Thông tin |
| :--- | :--- |
| Hệ điều hành và kiến trúc | Linux trên `amd64` hoặc `arm64` |
| Tệp thực thi | Khoảng 25 MB, liên kết tĩnh |
| Bộ nhớ thực tế (RSS) | Khoảng 40 MB khi kết nối, tùy khối lượng công việc |
| Cổng cục bộ | Trang quản trị và dịch vụ cung cấp số liệu chỉ lắng nghe trên giao diện nội bộ của máy (loopback) |

Chỉ sử dụng Cloudflareded trên máy chủ bạn sở hữu hoặc được phép quản trị.

## Giấy phép

Apache-2.0
