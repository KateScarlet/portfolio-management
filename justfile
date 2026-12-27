set shell := ["brush", "-c"]

# 默认构建全部
default: build

go_binary := "bin/server"
frontend_dir := "web"
dist_dir := frontend_dir / "dist"

# 构建全部（前端 + Go）
build: build-frontend build-backend build-backend-windows

# 构建 Go 后端
build-backend:
    go build -trimpath -ldflags="-s -w" -o {{go_binary}} ./cmd/server

# 交叉编译 Windows 版本 (amd64)
build-backend-windows:
    GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o {{go_binary}}.exe ./cmd/server

# 构建前端
build-frontend:
    cd {{frontend_dir}} && vp build

# 构建并运行生产模式
run: build
    ./{{go_binary}}

# 同时启动 Go 后端 + Vite 前端开发服务器
dev:
    just dev-backend & just dev-frontend

# 仅启动 Go 后端
dev-backend:
    air

# 仅启动 Vite 前端
dev-frontend:
    cd {{frontend_dir}} && vp dev

# 清理构建产物 + database
clean:
    rm -rf bin/
    rm -rf {{dist_dir}}

# 整理 Go 依赖
tidy:
    go mod tidy

# 代码检查（全部）
lint: lint-backend lint-frontend

# Go 代码检查
lint-backend:
    golangci-lint run

# 前端代码检查
lint-frontend:
    cd {{frontend_dir}} && vp lint .

# 代码格式化
fmt: fmt-backend fmt-frontend

# Go 代码格式化
fmt-backend:
    gofmt -s -w .

# 前端代码格式化
fmt-frontend:
    cd {{frontend_dir}} && vp fmt --ignore-path .oxfmtignore .

# 前端格式检查
fmt-check:
    cd {{frontend_dir}} && vp fmt --check --ignore-path .oxfmtignore .

# MyGo Web 客户端开发（WASM 热重载）
dev-mygo-web:
    cd client && go tool mygo dev -web

# MyGo 桌面客户端本地开发（Windows / Linux / macOS 原生窗口）
dev-mygo-desktop:
    cd client && go tool mygo dev

# MyGo Web 客户端生产构建（输出到 client/dist/web）
build-mygo-web:
    cd client && go tool mygo build -platform web -o dist

# MyGo Linux 桌面客户端构建（amd64）
build-mygo-linux:
    cd client && go tool mygo build -platform linux/amd64 -o dist

# MyGo Windows 桌面客户端交叉编译（amd64）
build-mygo-windows:
    cd client && go tool mygo build -platform windows/amd64 -skip-installer -o dist

# MyGo macOS 桌面客户端交叉编译（arm64 + amd64 Universal）
build-mygo-macos:
    cd client && go tool mygo build -platform darwin/universal -skip-dmg -o dist

# MyGo 全平台一键构建（Web + Linux + Windows + macOS）
build-mygo-all:
    cd client && go tool mygo build -platform web,linux/amd64,windows/amd64,darwin/universal -skip-installer -skip-dmg -o dist

# MyGo 客户端单元测试（含无头 UI 测试）
test-mygo:
    cd client && go test -race -count=1 ./...

