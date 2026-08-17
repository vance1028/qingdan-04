# BENZHI_README

## 项目说明

- 项目：vance1028/qingdan-04
- 项目用途：一个自动化流水线：把一份软件物料清单（SBOM）接进来，跟公告源比对，扣掉已批准的豁免， 按四条策略规则判一遍，汇总成运行报告，需要时落盘。不连网、不读外部文件，工具自带两份 目录，装好就能跑。
- Go 工具链：`golang:1.22`
- 前端工具链：无

## 标准构建、运行和测试命令

进入容器后执行：

```bash
# 编译
cd '/app' && GOTOOLCHAIN=local go build ./...

# 启动
cd '/app' && GOTOOLCHAIN=local go run ./cmd/qingdan

# 测试
cd '/app' && GOTOOLCHAIN=local go test ./...
```

## Docker 构建和进入容器

```bash
chmod +x build_benzhi_docker.sh
./build_benzhi_docker.sh benzhi-task-114-amd64 linux/amd64
./build_benzhi_docker.sh benzhi-task-114-arm64 linux/arm64
docker run -it benzhi-task-114-amd64:latest
docker run -it --platform linux/arm64 benzhi-task-114-arm64:latest
```

## 题目验证命令

1. 预期退出码 1：`go test ./internal/errs/ -run TestKind -count=1 -v`

## Bug 复现

Bug 现象、触发步骤和完整错误信息见 `BUG_REPRO.md`。
