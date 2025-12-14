#!/bin/bash

# 编译脚本，支持不同平台编译

# 默认编译当前平台
PLATFORM="$(go env GOOS)"

# 如果指定了平台参数，则使用指定平台
if [ $# -eq 1 ]; then
    PLATFORM=$1
fi

echo "开始编译 for $PLATFORM..."

# 设置输出文件名
OUTPUT="syncer"
if [ "$PLATFORM" = "windows" ]; then
    OUTPUT="syncer.exe"
fi

# 编译
GOOS=$PLATFORM go build -o $OUTPUT main.go

# 检查编译结果
if [ $? -eq 0 ]; then
    echo "编译成功！可执行文件：$OUTPUT"
    echo "平台：$PLATFORM"
    echo "文件大小：$(ls -lh $OUTPUT | awk '{print $5}')"
else
    echo "编译失败！"
    exit 1
fi

# 赋予执行权限（如果是当前平台）
if [ "$PLATFORM" = "$(go env GOOS)" ]; then
    chmod +x $OUTPUT
    echo "已赋予执行权限"
fi
