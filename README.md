# ParallelDownloader

基于 Range 分块并发的命令行下载器（Go 1.18+）。

## 构建

```bash
go build -o pd ./cmd
```

## 使用

```bash
./pd --url https://example.com/file.bin --out ./downloads/
./pd -u https://example.com/file.bin -o ./file.bin -c 8 -b 1048576 -r 5 -t 60
```

| 参数 | 说明 | 默认值 |
| --- | --- | --- |
| `-u, --url` | 下载地址（必填，仅支持 http/https） | - |
| `-o, --out` | 输出目录（以 `/` 结尾或已存在目录）或输出文件路径 | `./` |
| `-c, --concurrent` | 最大并发数 `[1, 1000]` | `20` |
| `-b, --block` | 分块大小（字节） | `1048576` (1MB) |
| `-r, --retrytimes` | 单块最大尝试次数 `[3, 100]` | `10` |
| `-t, --timeout` | 请求超时（秒）`[30, 1000]` | `30` |
| `-p, --proxy` | 是否使用环境变量代理 `[on/off]` | `on` |
| `--insecure` | 跳过 TLS 证书校验 | `false` |
| `--header` | 自定义请求头，格式 `Key:Value`，可重复 | - |

输出为目录时，文件名按 `Content-Disposition` > URL 路径的顺序确定；若 `--out` 指定了具体文件路径，则始终使用该文件名。服务器不支持 Range 时自动降级为单流下载。

## 目录结构

- `cmd/`：命令行入口
- `controller/`：下载流程编排（探测、分块、并发、重试、落盘）
- `entity/`：参数解析与校验、下载器状态、队列、文件管理
- `request/`：HTTP 请求与文件信息探测
- `common/`：通用工具
- `tools/excel/`：独立的 Excel 合并小工具（独立 Go module）

## 测试

```bash
go vet ./...
go test ./...
```
