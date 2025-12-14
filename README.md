# 文件同步工具

一个基于Go语言开发的文件同步命令行工具，包含服务端和客户端功能，可用于实时同步本地文件到远程服务器。

## 功能特性

### 服务端
1. 支持后台守护进程模式运行
2. 详细日志记录，默认保存到当前目录
3. 可配置监听端口和文件根目录
4. 支持多客户端同时上传

### 客户端
1. 命令行方式执行
2. 可指定上传到服务器的目标目录
3. 监听本地文件变化，实时上传
4. 打印详细的上传明细
5. 支持递归监听目录
6. 忽略特定目录（如sync_root、.git等）

## 编译方法

### 环境要求
- Go 1.16 或更高版本

### 直接编译
```bash
go build -o syncer main.go
```

### 使用编译脚本
```bash
# 编译当前平台
./build.sh

# 编译指定平台
./build.sh linux
./build.sh windows
./build.sh darwin
```

## 运行方法

### 服务端启动

#### 前台运行
```bash
./syncer -mode server -port 8080 -log ./syncer.log
```

#### 后台守护进程运行
```bash
./syncer -mode server -port 8080 -log ./syncer.log -daemon
```

### 客户端启动

#### 监听当前目录，上传到服务器的当前目录
```bash
./syncer -mode client -server http://localhost:8080 -monitor_dir . -dest_dir .
```

#### 监听指定目录，上传到服务器的对应目录
```bash
./syncer -mode client -server http://localhost:8080 -monitor_dir /users/tiger/abc -dest_dir /home/work/project
```

## 命令行参数说明

### 通用参数
| 参数 | 描述 | 默认值 | 必填 |
|------|------|--------|------|
| `-mode` | 运行模式，可选值：server、client | 无 | 是 |

### 服务端参数
| 参数 | 描述 | 默认值 |
|------|------|--------|
| `-port` | 服务端监听端口 | 8080 |
| `-daemon` | 是否以守护进程模式运行 | false |
| `-log` | 日志文件路径 | ./syncer.log |

### 客户端参数
| 参数 | 描述 | 默认值 |
|------|------|--------|
| `-server` | 服务器URL | http://localhost:8080 |
| `-monitor_dir` | 本地监听根目录 | . |
| `-dest_dir` | 服务器目标根目录 | . |
| `-ignore` | 要忽略的目录列表，用逗号分隔 | .git,sync_root |
| `-loglevel` | 日志级别：debug、info | info |

## 工作原理

1. **服务端**：启动HTTP服务器，监听指定端口，接收客户端的文件上传请求，将文件保存到指定的根目录下。

2. **客户端**：
   - 测试服务器连接
   - 递归添加本地目录到文件监听器
   - 上传目录中已有的所有文件
   - 监听文件变化事件（创建、修改、删除等）
   - 实时上传变化的文件到服务器
   - 保持相对路径结构
   - 示例：
     - 客户端监听目录：/users/tiger/abc
     - 服务端目标路径：/home/work/project
     - 文件/users/tiger/abc/a.txt变化时，上传至服务端的绝对路径：/home/work/project/a.txt
     - 文件/users/tiger/abc/subdir/b.txt变化时，上传至服务端的绝对路径：/home/work/project/subdir/b.txt

## 注意事项

1. 确保服务端和客户端的网络连接正常
2. 服务端需要有足够的磁盘空间存储上传的文件
3. 客户端监听的目录不宜过大，否则可能影响性能
4. 在某些环境下，fsnotify的实时监听功能可能受到限制
5. 守护进程模式下，日志将只输出到日志文件

## 目录结构

```
.
├── main.go          # 主程序文件，包含服务端和客户端代码
├── go.mod           # Go模块依赖
├── go.sum           # 依赖校验文件
├── build.sh         # 编译脚本
├── syncer           # 编译后的可执行文件
└── README.md        # 说明文档
```

## 技术栈

- Go 1.16
- fsnotify (文件监听)
- go-daemon (守护进程)
- 标准库 net/http (HTTP服务)

## 许可证

MIT
